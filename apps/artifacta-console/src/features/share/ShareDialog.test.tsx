import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ToastProvider } from "../../components/Toast";
import { ShareDialog } from "./ShareDialog";

const meta = (over: object = {}) => ({
  slug: "x",
  title: "Doc",
  visibility: "private",
  grantees: [{ id: "g1", email: "dana@aspora.com" }],
  root_domain: "",
  label: "",
  owner_email: "vivek@aspora.com",
  ...over,
});

function mockApi(m: object) {
  const calls: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    if (method === "GET" && url.includes("/artifacts/x")) return json(m);
    if (url.includes("/console/config")) return json({ org_name: "Aspora" });
    calls.push(
      `${method} ${url.replace(/^https?:\/\/[^/]+/, "")} ${init?.body ?? ""}`.trim(),
    );
    return json({});
  });
  return calls;
}
const json = (b: object) =>
  new Response(JSON.stringify(b), {
    headers: { "Content-Type": "application/json" },
  });

function renderDialog(onClose = () => {}) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <ShareDialog slug="x" open onClose={onClose} />
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe("ShareDialog", () => {
  beforeAll(() => {
    // jsdom lacks <dialog> modal methods.
    HTMLDialogElement.prototype.showModal = function () {
      this.setAttribute("open", "");
    };
    HTMLDialogElement.prototype.close = function () {
      this.removeAttribute("open");
    };
  });
  afterEach(() => vi.restoreAllMocks());

  it("falls back to Restricted when the server sends an unknown visibility", async () => {
    mockApi(meta({ visibility: "galaxy", grantees: [] }));
    renderDialog();
    const general = await screen.findByLabelText("General access");
    expect(general).toHaveValue("restricted");
    expect(
      screen.getByText(/Only people with access can open it/),
    ).toBeInTheDocument();
  });

  it("applies a general access choice as soon as it is picked", async () => {
    const calls = mockApi(meta());
    renderDialog();
    const user = userEvent.setup();
    await user.selectOptions(
      await screen.findByLabelText("General access"),
      "org",
    );
    await waitFor(() =>
      expect(calls).toEqual([
        expect.stringMatching(/^PATCH \/artifacts\/x\/visibility .*"org"/),
      ]),
    );
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  it("gives access when an email is entered, opening a private artifact to them", async () => {
    const calls = mockApi(meta({ grantees: [] }));
    renderDialog();
    const user = userEvent.setup();
    await user.type(
      await screen.findByLabelText("Add people by email"),
      "sam@aspora.com{Enter}",
    );
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[0]).toMatch(/^POST \/artifacts\/x\/grants .*sam@aspora.com/);
    expect(calls[1]).toMatch(/^PATCH \/artifacts\/x\/visibility .*"invited"/);
  });

  it("removes access at once, and restricts to the owner when the last person goes", async () => {
    const calls = mockApi(meta({ visibility: "invited" }));
    renderDialog();
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: "Remove dana@aspora.com" }),
    );
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[0]).toMatch(/^DELETE \/artifacts\/x\/grants\/g1/);
    expect(calls[1]).toMatch(/^PATCH \/artifacts\/x\/visibility .*"private"/);
  });

  it("rejects a typed value that isn't an email", async () => {
    const calls = mockApi(meta());
    renderDialog();
    const user = userEvent.setup();
    await user.type(
      await screen.findByLabelText("Add people by email"),
      "not-an-email{Enter}",
    );
    expect(
      screen.getByText("Not an email address: not-an-email"),
    ).toBeInTheDocument();
    expect(calls).toEqual([]);
  });

  it("shows the site address for link sharing and claims a custom name", async () => {
    const calls = mockApi(
      meta({ visibility: "link", root_domain: "art.example" }),
    );
    renderDialog();
    const user = userEvent.setup();
    expect(await screen.findByText("x.art.example")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Custom name"), "q4-report");
    await user.click(screen.getByRole("button", { name: "Claim" }));
    await waitFor(() =>
      expect(calls).toEqual([
        expect.stringMatching(/\/artifacts\/x\/label .*q4-report/),
      ]),
    );
  });

  it("points to link sharing for a site address when restricted", async () => {
    mockApi(meta({ root_domain: "art.example" }));
    renderDialog();
    expect(
      await screen.findByText(/is available with “Anyone with the link”/),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Custom name")).toBeNull();
  });
});
