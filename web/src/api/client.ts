import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

type Schemas = components["schemas"];

export type Project = Schemas["ProjectDTO"];
export type Client = Schemas["ClientDTO"];
export type Me = Schemas["MeOutputBody"];
export type Reference = Schemas["ReferenceOutputBody"];
export type CreateProjectBody = Schemas["CreateProjectInputBody"];
export type CreateClientBody = Schemas["CreateClientInputBody"];
export type Status = Project["status"];
export type Unit = Reference["units"][number];
export type Usage = Schemas["UsageOutputBody"];
export type Department = Schemas["DepartmentDTO"];
export type DepartmentBody = Schemas["DepartmentBody"];
export type Person = Schemas["UserDTO"];
export type DocumentSummary = Schemas["DocumentSummaryDTO"];
export type DocumentDetail = Schemas["DocumentDTO"];
export type DocumentKind = DocumentSummary["kind"];

const documentKindScope = {
  brief: "project",
  drawing: "project",
  render: "project",
  contract: "project",
  other: "project",
  sop: "library",
  template: "library",
} as const satisfies Record<DocumentKind, "project" | "library">;

const kindsFor = (scope: "project" | "library") =>
  (Object.keys(documentKindScope) as DocumentKind[]).filter((k) => documentKindScope[k] === scope);

export const projectDocumentKinds = kindsFor("project");
export const libraryDocumentKinds = kindsFor("library");
type ApiError = Schemas["ApiError"];

export const statusKeys = {
  active: true,
  on_hold: true,
  completed: true,
  cancelled: true,
} satisfies Record<Status, true>;

export const isStatus = (v: unknown): v is Status =>
  typeof v === "string" && Object.hasOwn(statusKeys, v);

export const api = createClient<paths>({ baseUrl: "/api" });

export class RequestError extends Error {
  readonly code: string;
  readonly fields: readonly string[];

  constructor(code: string, message: string, fields: readonly string[]) {
    super(message);
    this.name = "RequestError";
    this.code = code;
    this.fields = fields;
  }
}

export function toRequestError(error: ApiError | undefined, response: Response): RequestError {
  const fields = (error?.errors ?? []).flatMap((d) =>
    d.location ? [d.location.replace(/^(body|query|path)\./, "")] : [],
  );
  const code = error?.code ?? "internal";
  if (code.startsWith("invalid_")) fields.push(code.slice("invalid_".length));
  return new RequestError(code, error?.message ?? response.statusText, fields);
}

export function errorCode(err: unknown): string {
  if (err instanceof RequestError) return err.code;
  if (err instanceof TypeError) return "network";
  return "internal";
}
