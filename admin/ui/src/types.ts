// What the admin's API says about the site and its models.

export type FieldType = "boolean" | "integer" | "number" | "string" | "datetime" | "array" | "object";

export interface Field {
  name: string;
  type: FieldType;
  read_only: boolean;
  required: boolean;
  nullable: boolean;
  /** A string that holds long text: drawn as a text area. */
  text?: boolean;
}

export interface Model {
  name: string;
  slug: string;
  fields: Field[];
  search: boolean;
  sortable: string[];
  /** The yes-or-no fields a list can be narrowed by. */
  filters?: string[];
  list: string[];
  /** What the form takes and never shows, such as a password. */
  secrets?: { name: string; help?: string }[];
  /** The values a field can be given, for fields with a fixed set. */
  choices?: Record<string, string[]>;
  /** What this user may do with the model. */
  can?: { add: boolean; change: boolean; delete: boolean };
}

export interface Site {
  title: string;
  user: string;
  models: Model[];
}

export interface Config {
  title: string;
  password_login: boolean;
  /** Whether the sign-in is shared with the project's other pages. */
  session_cookie: boolean;
}

export interface Page {
  /** Left out by a store that pages by cursor and does not count. */
  count?: number;
  next: string | null;
  previous: string | null;
  results: Row[];
}

export type Row = Record<string, unknown>;
