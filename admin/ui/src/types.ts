// What the admin's API says about the site and its models.

export type FieldType = "boolean" | "integer" | "number" | "string" | "datetime" | "array" | "object";

export interface Field {
  name: string;
  type: FieldType;
  read_only: boolean;
  required: boolean;
  nullable: boolean;
}

export interface Model {
  name: string;
  slug: string;
  fields: Field[];
  search: boolean;
  sortable: string[];
  list: string[];
}

export interface Site {
  title: string;
  user: string;
  models: Model[];
}

export interface Config {
  title: string;
  password_login: boolean;
}

export interface Page {
  count: number;
  next: string | null;
  previous: string | null;
  results: Row[];
}

export type Row = Record<string, unknown>;
