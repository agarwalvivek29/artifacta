import { fromJson, type JsonValue } from "@bufbuild/protobuf";
import {
  ConsoleConfigSchema,
  LibraryResponseSchema,
  type ConsoleConfig,
  type LibraryResponse,
} from "@artifacta/schema/artifacta/v1/console_pb";
import { api } from "./client";

// New console endpoints are protojson-encoded proto messages (schema-first,
// ADR-0030), decoded with the generated schema. Unknown fields are ignored so a
// newer server never breaks an older cached console.
const opts = { ignoreUnknownFields: true };

export async function getLibrary(): Promise<LibraryResponse> {
  return fromJson(
    LibraryResponseSchema,
    await api<JsonValue>("GET", "/library"),
    opts,
  );
}

export async function getConsoleConfig(): Promise<ConsoleConfig> {
  return fromJson(
    ConsoleConfigSchema,
    await api<JsonValue>("GET", "/console/config"),
    opts,
  );
}
