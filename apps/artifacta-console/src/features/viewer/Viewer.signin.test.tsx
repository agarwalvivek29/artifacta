import { StrictMode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { browser, loginURL } from "../../app/signin";
import { ToastProvider } from "../../components/Toast";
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

function open(routes: Record<string, () => Response>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => routes[url]?.() ?? json(404, {})),
  );
  window.history.replaceState(null, "", "/a/x?v=2#top");
  return render(
    <StrictMode>
      <QueryClientProvider client={new QueryClient()}>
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
