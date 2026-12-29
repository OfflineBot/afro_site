import { useEffect, useRef, useState } from "react";

type Item = { id: number; name: string };

type Props = {
  label: string;
  items: Item[];
  isShown: (id: number) => boolean;
  onToggle: (id: number) => void;
  onShowAll: () => void;
  onHideAll: () => void;
  onOnly: (id: number) => void;
  colorOf?: (id: number) => string | undefined;
  metaOf?: (id: number) => string;
  sectionOf?: (id: number) => string;
};

export default function FilterMenu({
  label,
  items,
  isShown,
  onToggle,
  onShowAll,
  onHideAll,
  onOnly,
  colorOf,
  metaOf,
  sectionOf,
}: Props) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    addEventListener("pointerdown", away);
    addEventListener("keydown", esc);
    return () => {
      removeEventListener("pointerdown", away);
      removeEventListener("keydown", esc);
    };
  }, [open]);

  const shown = items.filter((item) => isShown(item.id)).length;
  const all = shown === items.length;

  return (
    <div className="filter-menu" ref={box}>
      <button className="btn" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
        {label}
        <span className={all ? "filter-count" : "filter-count narrowed"}>
          {shown}/{items.length}
        </span>
        <span className="caret">▾</span>
      </button>

      {open && (
        <div className="filter-pop">
          <div className="filter-pop-head">
            <span className="filter-spacer" />
            <button className="btn" onClick={onShowAll}>
              All
            </button>
            <button className="btn" onClick={onHideAll}>
              None
            </button>
          </div>
          {items.length === 0 ? (
            <div className="empty">nothing yet</div>
          ) : (
            <div className="filter-list">
              {items.map((item, index) => {
                const on = isShown(item.id);
                const section = sectionOf?.(item.id);
                const newSection =
                  section !== undefined && (index === 0 || sectionOf?.(items[index - 1].id) !== section);
                const color = colorOf?.(item.id);
                const meta = metaOf?.(item.id);
                return (
                  <div key={item.id}>
                    {newSection && <div className="filter-section">{section}</div>}
                    <div className="filter-line">
                      <button className="filter-item" aria-pressed={on} onClick={() => onToggle(item.id)}>
                        <span className="tick">{on ? "✓" : ""}</span>
                        {color && (
                          <span
                            className="swatch"
                            style={{ backgroundColor: on ? color : "var(--surface1)" }}
                          />
                        )}
                        <span className="filter-item-name">{item.name}</span>
                        {meta && <span className="chip-meta">{meta}</span>}
                      </button>
                      <button className="btn-ghost only" onClick={() => onOnly(item.id)}>
                        only
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
