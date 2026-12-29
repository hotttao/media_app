// Command media_app serves the independently authenticated media-agent MCP endpoint.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"media_app/app/biz/dal"
	assetrepo "media_app/app/biz/dal/repo/assets"
	productionrepo "media_app/app/biz/dal/repo/production"
	"media_app/app/biz/dal/repo/receipts"
	"media_app/app/biz/handler/assets"
	"media_app/app/biz/handler/catalogmcp"
	productiontools "media_app/app/biz/handler/production"
	assetservice "media_app/app/biz/service/assets"
	"media_app/app/biz/shared/client/definitions"
	"media_app/app/biz/shared/client/platform"
	"media_app/app/biz/workflow/catalogrun"
	"media_app/app/biz/workflow/production"
	"media_app/internal/mcpprotocol"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:18094", "loopback host and port for local integration")
	web := flag.String("web", "", "serve the independently built catalog UI from this directory")
	migrate := flag.Bool("migrate", false, "apply this service's migrations to its dedicated database before serving")
	dir := flag.String("migrations", "migrations", "migration directory")
	flag.Parse()
	if err := run(*addr, *dir, *web, *migrate); err != nil {
		log.Fatal(err)
	}
}

func run(addr, dir, web string, migrate bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("catalog requires a loopback listener")
	}
	auth, err := catalogmcp.LoadCredentials(os.Getenv("CATALOG_AUTH_FILE"))
	if err != nil {
		return err
	}
	oauth, err := catalogmcp.NewOAuth(os.Getenv("CATALOG_OAUTH_ORIGIN"), os.Getenv("CATALOG_OAUTH_CALLBACK"), auth)
	if err != nil {
		return err
	}
	agents, err := platform.Load(os.Getenv("CATALOG_PLATFORM_FILE"))
	if err != nil {
		return err
	}
	dsn := os.Getenv("CATALOG_DSN")
	if dsn == "" {
		return errors.New("CATALOG_DSN is required")
	}
	if migrate {
		if err := dal.Migrate(dir, dsn); err != nil {
			return errors.New("catalog migration failed, verify database and migration directory")
		}
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return errors.New("cannot connect to catalog database")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("cannot open catalog pool")
	}
	defer pool.Close()
	pool.SetMaxOpenConns(12)
	pool.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Exec("SELECT 1 FROM catalog_receipts,catalog_assets,catalog_scopes,catalog_memberships,catalog_projects LIMIT 0").Error; err != nil {
		return errors.New("catalog schema is unavailable, check dedicated database and -migrate")
	}
	executor := catalogrun.Runner{Tx: dal.NewTxRunner(db), Receipts: receipts.New(db)}
	remote, err := workflowClient(agents, os.Getenv("CATALOG_WORKFLOW_FILE"))
	if err != nil {
		return errors.New("invalid workflow connection configuration")
	}
	tools := assets.ToolsWithDefinitions(assetrepo.New(db), remote)
	tools = append(tools, assets.ExtendedTools(assetrepo.New(db), remote)...)
	projects := &production.Service{Store: productionrepo.New(db), Assets: assetservice.New(assetrepo.New(db)), Source: assetrepo.New(db), Workflow: remote}
	tools = append(tools, productiontools.Tools(projects, remote)...)
	var endpoint http.Handler
	if agents != nil {
		owners := map[string]catalogmcp.PlatformOwner{}
		for _, u := range agents.Users() {
			owners[u.ExternalID] = catalogmcp.PlatformOwner{Owner: u.Owner, ReadOnly: u.ReadOnly}
		}
		endpoint, err = catalogmcp.NewWithPlatform("media-agent", auth, executor, tools, agents.Verifier, owners, oauth)
	} else {
		endpoint, err = catalogmcp.New("media-agent", auth, executor, tools, oauth)
	}
	if err != nil {
		return err
	}
	h := server.Default(server.WithHostPorts(addr), server.WithMaxRequestBodySize(2<<20), server.WithReadTimeout(10*time.Second), server.WithSenseClientDisconnection(true), server.WithWriteTimeout(30*time.Second))
	oauth.Register(h)
	h.GET("/health", func(ctx context.Context, c *app.RequestContext) {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if pool.PingContext(ctx) != nil {
			c.Status(503)
			return
		}
		c.Status(200)
	})
	h.POST("/mcp", func(ctx context.Context, c *app.RequestContext) {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		mcpprotocol.ServeHertz(ctx, c, endpoint)
	})
	if err := catalogmcp.RegisterApplication(h, web, auth, executor, tools, agents, oauth); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	projects.Start(ctx)
	assets.StartReconciliation(ctx, assetrepo.New(db), remote)
	h.Spin()
	return nil
}

// Select once at startup. With a managed connection, never read or fall
// back to any standalone Workflow credentials, even for an unmapped owner.
func workflowClient(agents *platform.Connection, standalone string) (*definitions.Client, error) {
	if agents != nil {
		return definitions.Managed(agents.WorkflowCatalog), nil
	}
	return definitions.Load(standalone)
}
