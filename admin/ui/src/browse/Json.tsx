import type { ReactNode } from "react";

/** Where a value leads, if anywhere: an id in a list leads to its object. */
export type LinkFor = (key: string | null, value: string | number) => string | null;

interface Props {
  value: unknown;
  linkFor?: LinkFor | null;
  indent?: string;
  name?: string | null;
}

// A value drawn as indented JSON, with links where a value leads somewhere.
export function Json({ value, linkFor = null, indent = "", name = null }: Props): ReactNode {
  if (value === null || typeof value === "boolean") return <span className="b">{String(value)}</span>;
  if (typeof value === "number") {
    const to = linkFor?.(name, value);
    return to ? <a href={to}>{String(value)}</a> : <span className="n">{String(value)}</span>;
  }
  if (typeof value === "string") {
    const text = JSON.stringify(value);
    const to = /^https?:\/\/|^\//.test(value) && !/\s/.test(value) ? value : linkFor?.(name, value);
    return to ? <a href={to}>{text}</a> : <span className="s">{text}</span>;
  }
  const inner = indent + "  ";
  if (Array.isArray(value)) {
    if (value.length === 0) return "[]";
    return (
      <>
        {"[\n"}
        {value.map((item, i) => (
          <span key={i}>
            {inner}
            <Json value={item} linkFor={linkFor} indent={inner} />
            {i < value.length - 1 ? ",\n" : "\n"}
          </span>
        ))}
        {indent + "]"}
      </>
    );
  }
  const entries = Object.entries(value as Record<string, unknown>);
  if (entries.length === 0) return "{}";
  return (
    <>
      {"{\n"}
      {entries.map(([key, item], i) => (
        <span key={key}>
          {inner}
          <span className="k">{JSON.stringify(key)}</span>
          {": "}
          <Json value={item} linkFor={linkFor} indent={inner} name={key} />
          {i < entries.length - 1 ? ",\n" : "\n"}
        </span>
      ))}
      {indent + "}"}
    </>
  );
}
