import { api, enc } from "./client";
import type { WireArtifactDetail, WireComment, WireMe } from "./wire";

export const getMe = () => api<WireMe>("GET", "/me");
export const getArtifact = (slug: string) =>
  api<WireArtifactDetail>("GET", `/artifacts/${enc(slug)}`);
export const setVisibility = (slug: string, visibility: string) =>
  api<void>("PATCH", `/artifacts/${enc(slug)}/visibility`, { visibility });
export const addGrant = (slug: string, email: string) =>
  api<void>("POST", `/artifacts/${enc(slug)}/grants`, { email });
export const removeGrant = (slug: string, id: string) =>
  api<void>("DELETE", `/artifacts/${enc(slug)}/grants/${enc(id)}`);
export const setLabel = (slug: string, label: string) =>
  api<void>("PATCH", `/artifacts/${enc(slug)}/label`, { label });
export const editArtifact = (
  slug: string,
  title: string,
  description: string,
) => api<void>("PATCH", `/artifacts/${enc(slug)}`, { title, description });

export const listComments = (slug: string, version: number) =>
  api<WireComment[]>(
    "GET",
    `/artifacts/${enc(slug)}/comments?version=${version}`,
  );
export const postComment = (
  slug: string,
  body: {
    body: string;
    version?: number;
    parent_id?: string;
    anchor?: WireComment["anchor"];
  },
) => api<WireComment>("POST", `/artifacts/${enc(slug)}/comments`, body);
export const resolveComment = (slug: string, id: string) =>
  api<void>("POST", `/artifacts/${enc(slug)}/comments/${enc(id)}/resolve`);

export const rawURL = (slug: string, version: number) =>
  `/a/${enc(slug)}/v/${version}/raw`;
