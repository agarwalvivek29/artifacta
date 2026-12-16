import { render, screen } from "@testing-library/react";
import { ToastProvider } from "../../components/Toast";
import { ShareDialog } from "./ShareDialog";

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

  it("falls back to Private when the server sends an unknown visibility", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(
        JSON.stringify({
          slug: "x",
          title: "Doc",
          visibility: "galaxy",
          grantees: [],
          root_domain: "",
          label: "",
        }),
        {
          headers: { "Content-Type": "application/json" },
        },
      ),
    );
    render(
      <ToastProvider>
        <ShareDialog slug="x" open onClose={() => {}} />
      </ToastProvider>,
    );
    const priv = await screen.findByRole("button", { name: "Private" });
    expect(priv).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText(/Only you can open it/)).toBeInTheDocument();
  });
});
