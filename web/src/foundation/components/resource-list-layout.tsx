// ui_workflow/src/foundation/components/resource-list-layout.tsx
export function ListPagination({
  page,
  pageSize,
  total,
  onPage,
}: {
  page: number;
  pageSize: number;
  total: number;
  onPage: (page: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / pageSize));
  return (
    <nav className="media-pagination" aria-label="分页">
      <span className="ma-hint">
        共 {total} 项 · 第 {page} / {pages} 页
      </span>
      <div>
        <button type="button" className="ma-secondary" disabled={page <= 1} onClick={() => onPage(page - 1)}>
          上一页
        </button>
        <button
          type="button"
          className="ma-secondary"
          disabled={page >= pages}
          onClick={() => onPage(page + 1)}
        >
          下一页
        </button>
      </div>
    </nav>
  );
}
