package assets

import (
	d "media_app/app/biz/domain/discovery"
	"media_app/app/biz/service/assets"
	"media_app/app/biz/service/discovery"
	"media_app/app/biz/shared/catalog"
)

type ExtendedRepository interface {
	discovery.Repository
	assets.ResourceRepository
}

func ExtendedTools(repo ExtendedRepository, remote assets.Gateway) []catalog.Tool {
	s := discovery.Service{Repo: repo, Workflow: remote}
	releases := catalog.Define("list_asset_releases", "按工作流服务授权列出可配置适用性的版本。", false, s.Releases)
	releases.Remote = true
	return append(resourceTools(assets.ResourceService{Repo: repo, Workflow: remote}),
		releases,
		catalog.Define("save_category", "创建、移动或重命名分类，expected_revision 是当前分类体系修订，新体系使用 0。", true, s.Category),
		catalog.Define("list_categories", "按 ID 列出分类和各体系当前修订。", false, discovery.List(repo.Categories, func(c d.Category) string { return c.CategoryID })),
		catalog.Define("save_scope_rules", "整体替换范围的分类映射和按用途借用。coverage=self 或 subtree，最多 64 条。", true, s.Scope),
		catalog.Define("list_scope_rules", "列出范围规则、启用状态和修订。", false, discovery.List(repo.ScopeRules, func(c d.ScopeRules) string { return c.ScopeID })),
		catalog.Define("save_applicability", "整体替换资产或工作流版本的适用条件。effect=include、exclude、exclusive（实例）或 general（上级分类）。新对象修订 0。", true, s.Rules),
		catalog.Define("list_applicability", "列出业务适用规则及修订。可执行性需要再次核验。", false, discovery.List(repo.Applicabilities, func(c d.Applicability) string { return c.ID })),
		catalog.Define("discover_candidates", "按实例、范围、用途和分类找候选。超限 truncated 或待核验时，不能据此判断对象不存在。非执行许可。", false, s.Discover),
	)
}
