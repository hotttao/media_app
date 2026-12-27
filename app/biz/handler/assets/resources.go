package assets

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	model "media_app/app/biz/domain/assets"
	service "media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
)

// Complete the admission and save the receipt in a single caller transaction.
func admissionTool[I any](s service.ResourceService, name, description, prefix string, prepare func(context.Context, string, I) error) catalog.Tool {
	t := catalog.Define(name, description, true, func(ctx context.Context, owner string, _ I) (model.ResourceUse, error) {
		return s.Repo.AcceptAdmission(ctx, owner, prefix+catalog.RequestKey(ctx))
	})
	t.Preflight = func(ctx context.Context, owner string, raw json.RawMessage) error {
		var input I
		if err := json.Unmarshal(raw, &input); err != nil {
			return catalog.Fail("invalid_input", nil)
		}
		return prepare(ctx, owner, input)
	}
	return t
}
func resourceTools(s service.ResourceService) []catalog.Tool {
	return []catalog.Tool{
		admissionTool(s, "upload_asset_image", "上传 1 MiB 内 PNG、JPEG 或 GIF 图片。默认 main 序号 0，其他用途 packaging、closeup、reference 序号 0 至 99。保留旧版。", "upload:", s.Upload),
		admissionTool(s, "admit_asset_resource", "核对同声明的生成结果并按用途入库，默认 closeup 序号 0。", "admit:", s.Admit),
		catalog.Define("list_asset_outputs", "按资产声明列出可选生成结果，逐页核对工作流授权。", false, s.Outputs),
		catalog.Define("list_asset_resources", "按修订倒序列出当前图片，history=true 同时列出历史使用。", false, s.List),
		catalog.Define("preview_asset_resource", "按资产和资源核对使用权后读取图片。", false, s.Preview),
		catalog.Define("trace_asset_resource", "按资产追溯来源或下游。direction 为 upstream、downstream 或 both，depth 默认 4，最大 32。", false, s.Trace),
	}
}

func StartReconciliation(ctx context.Context, repo service.ResourceRepository, remote service.Gateway) {
	s := service.ResourceService{Repo: repo, Workflow: remote}
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			if err := s.Reconcile(ctx); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "asset retention reconciliation deferred")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
