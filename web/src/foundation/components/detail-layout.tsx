// Adapted from ui_workflow/src/foundation/components/detail-layout.tsx.
// A detail sheet shares its section order and labels with the edit form.
import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

export function DetailSection({
  title,
  icon: Icon,
  children,
}: {
  title: string;
  icon: LucideIcon;
  children: ReactNode;
}) {
  return (
    <div className="media-detail-section">
      <h3>
        <Icon />
        {title}
      </h3>
      {children}
    </div>
  );
}

export function DetailField({ label, children }: { label: string; children?: ReactNode }) {
  const empty = children === undefined || children === null || children === "";
  return (
    <div>
      <dt>{label}</dt>
      <dd>{empty ? <span className="ma-hint">未填写</span> : children}</dd>
    </div>
  );
}

export function DetailFieldGrid({ children }: { children: ReactNode }) {
  return <dl className="media-detail-fields">{children}</dl>;
}
