import { frameDocument, parseBridgeMessage } from "./inject";

const frame = {} as Window;
const msg = (data: unknown, source: unknown = frame) =>
  ({ data, source }) as MessageEvent;

describe("frame document", () => {
  it("strips meta refresh and appends the bridge as one closed script", () => {
    const doc = frameDocument(
      '<head><meta http-equiv="refresh" content="0;url=/"><META HTTP-EQUIV=Refresh content=1></head><p>hi</p>',
    );
    expect(doc).not.toMatch(/http-equiv/i);
    expect(doc).toContain("<p>hi</p>");
    expect(doc.match(/<script>/g)).toHaveLength(1);
    expect(doc.trimEnd().endsWith("</script>")).toBe(true);
    // The bridge body itself never contains a premature closing tag.
    expect(
      doc.slice(doc.indexOf("<script>")).match(/<\/script/gi),
    ).toHaveLength(1);
  });
});

describe("bridge message validation", () => {
  it("drops messages from anything but our frame", () => {
    expect(
      parseBridgeMessage(
        msg({ source: "artifacta", type: "hn-ready" }, window),
        frame,
      ),
    ).toBeNull();
    expect(
      parseBridgeMessage(msg({ source: "artifacta", type: "hn-ready" }), null),
    ).toBeNull();
  });

  it("drops untagged, unknown and malformed messages", () => {
    expect(parseBridgeMessage(msg({ type: "hn-ready" }), frame)).toBeNull();
    expect(
      parseBridgeMessage(msg({ source: "artifacta", type: "steal" }), frame),
    ).toBeNull();
    expect(parseBridgeMessage(msg("string"), frame)).toBeNull();
    expect(
      parseBridgeMessage(msg({ source: "artifacta", type: "hn-focus" }), frame),
    ).toBeNull();
  });

  it("drops empty or oversized selections and coerces fields", () => {
    expect(
      parseBridgeMessage(
        msg({ source: "artifacta", type: "hn-selection", quote: "   " }),
        frame,
      ),
    ).toBeNull();
    expect(
      parseBridgeMessage(
        msg({
          source: "artifacta",
          type: "hn-selection",
          quote: "x".repeat(2001),
        }),
        frame,
      ),
    ).toBeNull();
    const m = parseBridgeMessage(
      msg({
        source: "artifacta",
        type: "hn-selection",
        quote: "hello",
        prefix: "p".repeat(100),
        start: "4",
        end: 9.7,
        rect: { left: "10", bottom: null },
      }),
      frame,
    );
    expect(m).toEqual({
      type: "hn-selection",
      quote: "hello",
      prefix: "p".repeat(64),
      suffix: "",
      start: 4,
      end: 9,
      block: false,
      rect: { left: 10, top: 0, bottom: 0 },
    });
  });

  it("validates layout and hover reports", () => {
    const m = parseBridgeMessage(
      msg({
        source: "artifacta",
        type: "hn-layout",
        vh: 800,
        items: [{ id: 7, top: "12", bottom: 30 }, null, { top: 1 }],
      }),
      frame,
    );
    expect(m).toEqual({
      type: "hn-layout",
      vh: 800,
      items: [{ id: "7", top: 12, bottom: 30 }],
    });
    expect(
      parseBridgeMessage(
        msg({
          source: "artifacta",
          type: "hn-layout",
          items: new Array(501).fill({ id: "x" }),
        }),
        frame,
      ),
    ).toBeNull();
    expect(
      parseBridgeMessage(
        msg({ source: "artifacta", type: "hn-layout", items: "no" }),
        frame,
      ),
    ).toBeNull();
    expect(
      parseBridgeMessage(
        msg({
          source: "artifacta",
          type: "hn-hover",
          top: "NaN",
          bottom: 5,
          left: Infinity,
        }),
        frame,
      ),
    ).toEqual({ type: "hn-hover", top: 0, bottom: 5, left: 0 });
  });
});
