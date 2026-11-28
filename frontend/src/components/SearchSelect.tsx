import { useEffect, useId, useMemo, useRef, useState } from "react";

export interface SearchOption {
  value: string;
  label: string;
  /** Secondary text shown beside the label, and also searched. */
  hint?: string;
}

/**
 * A type-to-filter picker, used wherever a vehicle or a geofence is chosen.
 *
 * A plain <select> is fine for four demo vehicles and unusable for the
 * thousands this system is meant to scale to: no search, no keyboard
 * narrowing, and a list that has to be scrolled past the fold. This filters
 * on both the label and the secondary hint, so a vehicle can be found by
 * driver name as readily as by registration.
 *
 * Filtering is client-side over the already-loaded list. At fleet sizes
 * where that list itself is too big to hold, this is the component that
 * grows a debounced server-side search — the props would not change.
 */
export function SearchSelect({
  options,
  value,
  onChange,
  placeholder = "Type to search…",
  anyLabel,
  disabled,
  required,
  id,
  ariaLabel,
}: {
  options: SearchOption[];
  /** "" means nothing selected, or the anyLabel entry when one is given. */
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  /** When set, "" becomes a real first choice with this label, e.g. "All vehicles". */
  anyLabel?: string;
  disabled?: boolean;
  required?: boolean;
  id?: string;
  ariaLabel?: string;
}) {
  // useId() yields ":r3:", which is a valid id attribute but not a valid CSS
  // selector. The colons are stripped so the id stays usable in a stylesheet,
  // a label's htmlFor and a test selector alike.
  const generated = useId().replace(/:/g, "");
  const inputId = id ?? `combo-${generated}`;
  const listId = `${inputId}-list`;

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);

  const boxRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const all = useMemo<SearchOption[]>(
    () => (anyLabel !== undefined ? [{ value: "", label: anyLabel }, ...options] : options),
    [anyLabel, options],
  );

  const selected = all.find((o) => o.value === value);

  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return all;
    return all.filter((o) => `${o.label} ${o.hint ?? ""}`.toLowerCase().includes(q));
  }, [all, query]);

  // Keep the highlight on a real row as the list narrows.
  useEffect(() => setActive(0), [query, open]);

  // A click anywhere else dismisses the list without changing the selection.
  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(event.target as Node)) {
        setOpen(false);
        setQuery("");
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  function choose(option: SearchOption) {
    onChange(option.value);
    setQuery("");
    setOpen(false);
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    switch (event.key) {
      case "ArrowDown":
        event.preventDefault();
        setOpen(true);
        setActive((i) => Math.min(i + 1, matches.length - 1));
        break;
      case "ArrowUp":
        event.preventDefault();
        setActive((i) => Math.max(i - 1, 0));
        break;
      case "Enter":
        if (open && matches[active]) {
          event.preventDefault();
          choose(matches[active]);
        }
        break;
      case "Escape":
        setOpen(false);
        setQuery("");
        break;
      default:
        break;
    }
  }

  return (
    <div className="combo" ref={boxRef}>
      <input
        ref={inputRef}
        id={inputId}
        type="text"
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-label={ariaLabel}
        aria-activedescendant={open && matches[active] ? `${listId}-${active}` : undefined}
        autoComplete="off"
        disabled={disabled}
        // Only blocks submission when nothing has been picked; once a choice
        // is made the field holds its label and satisfies the constraint.
        required={required}
        value={open ? query : (selected?.label ?? "")}
        placeholder={selected ? selected.label : placeholder}
        onChange={(e) => {
          setQuery(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        onBlur={() => {
          setOpen(false);
          setQuery("");
        }}
        onKeyDown={onKeyDown}
      />

      {open && (
        <ul className="combo-panel" id={listId} role="listbox">
          {matches.length === 0 && (
            <li className="combo-empty">No match for “{query.trim()}”</li>
          )}
          {matches.map((option, i) => (
            <li
              key={option.value || "__any"}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={option.value === value}
              className={`combo-option${i === active ? " is-active" : ""}`}
              onMouseEnter={() => setActive(i)}
              // mousedown, not click: the input's blur would close the list
              // before a click ever lands.
              onMouseDown={(e) => {
                e.preventDefault();
                choose(option);
              }}
            >
              <span className="combo-label">{option.label}</span>
              {option.hint && <span className="combo-hint">{option.hint}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
