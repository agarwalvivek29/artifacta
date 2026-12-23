import { StrictMode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { browser, loginURL, rememberSignOut } from "../../app/signin";
import { ToastProvider } from "../../components/Toast";
import { cameFromConsole } from "./back";
import { Viewer } from "./Viewer";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const artifact = {
  slug: "x",
  title: "Shared page",
  visibility: "link",
  latest_version: 1,
  versions: [{ n: 1, content_type: "image/png" }],
};

function open(
  routes: Record<string, () => Response>,
  client = new QueryClient(),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => routes[url]?.() ?? json(404, {})),
  );
  window.history.replaceState(null, "", "/a/x?v=2#top");
  return render(
    <StrictMode>
      <QueryClientProvider client={client}>
        <ToastProvider>
          <MemoryRouter initialEntries={["/a/x"]}>
            <Routes>
              <Route path="/a/:slug" element={<Viewer />} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </QueryClientProvider>
    </StrictMode>,
  );
}

const signedOut = { "/me": () => json(401, {}) };
const signedIn = { "/me": () => json(200, { sub: "u", email: "me@x.co" }) };
const target = "/login?redirect_url=%2Fa%2Fx%3Fv%3D2%23top";

describe("viewer sign-in", () => {
  let leaveTo: ReturnType<typeof vi.spyOn>;
  beforeEach(() => {
    sessionStorage.clear();
    leaveTo = vi.spyOn(browser, "leaveTo").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("sends a signed-out viewer to sign in, once, and back to this page", async () => {
    open(signedOut);
    expect(await screen.findByText("Taking you to sign in…")).toBeVisible();
    await waitFor(() => expect(leaveTo).toHaveBeenCalledTimes(1));
    expect(leaveTo).toHaveBeenCalledWith(target);
    expect(screen.queryByText(/isn’t available/)).toBeNull();
  });

  it("asks instead of looping when they come back still signed out", async () => {
    open(signedOut).unmount();
    sessionStorage.setItem(
      "artifacta:signin-tried",
      JSON.stringify({ path: "/a/x", at: Date.now() }),
    );
    leaveTo.mockClear();
    open(signedOut);
    expect(
      await screen.findByText("Sign in to view this artifact"),
    ).toBeVisible();
    expect(leaveTo).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(leaveTo).toHaveBeenCalledWith(target);
  });

  it("asks first when they go back to an artifact after signing out", async () => {
    rememberSignOut();
    open(signedOut);
    expect(await screen.findByText("You signed out.")).toBeVisible();
    expect(leaveTo).not.toHaveBeenCalled();
  });

  it("stays put when the session ends while an artifact is open", async () => {
    const routes: Record<string, () => Response> = {
      ...signedIn,
      "/artifacts/x": () => json(200, artifact),
    };
    const client = new QueryClient();
    open(routes, client);
    await screen.findByAltText("Shared page");
    routes["/me"] = signedOut["/me"];
    delete routes["/artifacts/x"];
    await Promise.all([
      client.refetchQueries({ queryKey: ["me"] }),
      client.refetchQueries({ queryKey: ["artifact", "x"] }),
    ]);
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeVisible();
    expect(screen.getByAltText("Shared page")).toBeInTheDocument();
    expect(leaveTo).not.toHaveBeenCalled();
  });

  it("goes Back only to other console pages, never to sign-in", () => {
    const here = "https://h.co/a/x";
    expect(cameFromConsole("https://h.co/", here)).toBe(true);
    expect(cameFromConsole("https://h.co/docs/cli", here)).toBe(true);
    for (const from of [
      "",
      "https://idp.co/",
      "https://h.co/login?redirect_url=%2Fa%2Fx",
      "https://h.co/callback?code=1",
      "https://h.co/a/x",
    ])
      expect(cameFromConsole(from, here)).toBe(false);
  });

  it("tells a signed-in viewer without access that it isn't available", async () => {
    open(signedIn);
    expect(
      await screen.findByText("This artifact isn’t available"),
    ).toBeVisible();
    expect(leaveTo).not.toHaveBeenCalled();
  });

  it("opens a link-shared artifact without signing in", async () => {
    open({
      ...signedOut,
      "/artifacts/x": () => json(200, artifact),
    });
    expect(await screen.findByAltText("Shared page")).toBeInTheDocument();
    expect(
      await screen.findByRole("link", { name: "Sign in" }),
    ).toHaveAttribute("href", loginURL());
    expect(leaveTo).not.toHaveBeenCalled();
  });
});
