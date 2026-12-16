// JSON shapes of the EXISTING hand-built endpoints (GET /artifacts/{slug},
// /artifacts/{slug}/comments, /me). They predate the schema-first rule and are
// not protojson-encoded, so they cannot use generated proto types directly.
// Tracked for migration to proto response messages (ADR-0030 follow-up); new
// endpoints added for the console use generated types from @artifacta/schema.

export interface WireMe {
  sub: string;
  email: string;
  kind: "user" | "service_account";
}

export interface WireVersion {
  n: number;
  created_at?: string;
  content_type?: string;
  note?: string;
}

export interface WireGrantee {
  id: string;
  email?: string;
  sub?: string;
}

export interface WireArtifactDetail {
  slug: string;
  title: string;
  description: string;
  visibility: string;
  latest_version: number;
  is_owner: boolean;
  via_upload: boolean;
  upload_enabled: boolean;
  versions?: WireVersion[];
  label: string;
  subdomain_url: string;
  root_domain: string;
  grantees?: WireGrantee[] | null;
  owner_email?: string;
}

export interface WireAnchor {
  quote: string;
  prefix?: string;
  suffix?: string;
  start: number;
  end: number;
}

export interface WireComment {
  id: string;
  version: number;
  author_email: string;
  created_at?: string;
  body: string;
  resolved: boolean;
  anchor?: WireAnchor;
  parent_id?: string;
}
