package assets

import (
	"bytes"
	"context"
	"encoding/json"

	policy "media_app/app/biz/policy/assets"
	service "media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/shared/client/definitions"
)

func Tools(repo service.Repository) []catalog.Tool {
	return ToolsWithDefinitions(repo, nil)
}

func ToolsWithDefinitions(repo service.Repository, client *definitions.Client) []catalog.Tool {
	s := service.New(repo)
	save := define("save_asset", "创建资产或替换当前资料（JSON 对象，最多 64 KiB）。更新须同时提供 asset_id 和 expected_revision，不能更换 definition_id。已接入工作流时验证声明可读性，不校验可执行性。", true, s.Save, assetResult)
	if client != nil {
		save.Preflight = verifyDefinition(client)
	}
	list := catalog.Define("list_asset_definitions", "只读。通过工作流服务列出当前主体可读的声明摘要。limit 默认 20，允许 1 至 50，使用 next_after 翻页。", false,
		func(ctx context.Context, owner string, in listDefinitions) (definitions.Page, error) {
			_, size, ok := policy.Pagination(in.After, in.Limit)
			if !ok {
				return definitions.Page{}, catalog.Fail("invalid_input", nil)
			}
			return client.List(ctx, owner, in.After, size)
		})
	list.Remote = true
	describe := catalog.Define("describe_asset_definition", "只读。按 definition_id 获取当前主体可读的声明摘要、字段名称、类型、数字路径和重复标记。truncated 表示字段未完整展开。", false,
		func(ctx context.Context, owner string, in describeDefinition) (definitions.Description, error) {
			id, ok := policy.ID(in.DefinitionID)
			if !ok {
				return definitions.Description{}, catalog.Fail("invalid_input", nil)
			}
			return client.Describe(ctx, owner, id.String())
		})
	describe.Remote = true
	return []catalog.Tool{
		save, list, describe,
		define("list_assets", "只读。按资产 ID 升序列出所有获授权资产及所属范围，包含未归类资产。query 按名称子串匹配，limit 默认 20，允许 1 至 50，使用 next_after 翻页。", false, s.ListAssets, searchResult),
		define("list_scopes", "只读。按范围 ID 升序列出获授权范围，limit 默认 20，允许 1 至 50，使用 next_after 翻页。", false, s.ListScopes, scopePageResult),
		define("get_asset", "只读。按资产 ID 获取当前主体有权访问的完整资料及修订号。", false, s.Get, assetResult),
		define("create_scope", "在当前主体下创建检索范围，重名时返回已有范围。", true, s.CreateScope, scopeResult),
		define("attach_asset_scope", "将资产加入一个检索范围，保留其余归属。重复加入无额外影响。", true, s.Attach, membershipResult),
		define("detach_asset_scope", "只移除指定范围与资产的关联，重复移除无额外影响。", true, s.Detach, membershipResult),
		define("search_assets", "只读。按一个或多个获授权范围的并集查询摘要和命中范围，按资产 ID 升序去重。limit 默认 20，允许 1 至 50。将 next_after 作为下页 after，空字符串表示结束。", false, s.Search, searchResult),
	}
}

// Keep serialization at the tool boundary. In particular, profile bytes
// are a JSON object, not a base64-encoded byte slice.
func define[I, D, O any](name, description string, write bool, run func(context.Context, string, I) (D, error), present func(D) O) catalog.Tool {
	return catalog.Define(name, description, write, func(ctx context.Context, owner string, in I) (O, error) {
		result, err := run(ctx, owner, in)
		if err != nil {
			var zero O
			return zero, err
		}
		return present(result), nil
	})
}

type listDefinitions struct {
	After string `json:"after,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}

type describeDefinition struct {
	DefinitionID string `json:"definition_id"`
}

func verifyDefinition(client *definitions.Client) func(context.Context, string, json.RawMessage) error {
	return func(ctx context.Context, owner string, raw json.RawMessage) error {
		var in service.SaveAsset
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		dec.UseNumber()
		if dec.Decode(&in) != nil {
			return catalog.Fail("invalid_input", nil)
		}
		id, ok := policy.ID(in.DefinitionID)
		if !ok {
			return catalog.Fail("invalid_input", nil)
		}
		return client.Verify(ctx, owner, id.String())
	}
}
