import { useEffect, useRef, useState } from "react";
import type { RefObject } from "react";
import { Dialog } from "@base-ui/react/dialog";
import { Check, ChevronLeft, ChevronRight, Copy, Link2, X } from "lucide-react";
import { Evidence } from "./Evidence";
import { finding, requirements } from "./capture";
import { agentName, checkTitle, guides } from "./guide";
import { rowKey, VerdictBadge } from "./shared";
import type { MatrixRow } from "./types";

type Props = {
  selected: MatrixRow | null;
  rows: MatrixRow[];
  navigation: MatrixRow[];
  agents: string[];
  returnFocus: RefObject<HTMLElement | null>;
  onSelect: (row: MatrixRow) => void;
  onClose: () => void;
};

export function Details({ selected, rows, navigation, agents, returnFocus, onSelect, onClose }: Props) {
  const [displayed, setDisplayed] = useState<MatrixRow | null>(selected);
  const [copyState, setCopyState] = useState<{ kind: string; ok: boolean; text: string } | null>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (selected) setDisplayed(selected);
    setCopyState(null);
    bodyRef.current?.scrollTo({ top: 0 });
  }, [selected]);

  const row = selected ?? displayed;

  async function copy(kind: string, text: string, success: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopyState({ kind, ok: true, text: success });
    } catch {
      setCopyState({ kind, ok: false, text: "Couldn’t copy automatically. Select the text and copy it manually." });
    }
  }

  const guide = row ? guides[row.check] : undefined;
  const index = row ? navigation.findIndex((item) => rowKey(item) === rowKey(row)) : -1;
  const previous = index > 0 ? navigation[index - 1] : undefined;
  const next = index >= 0 && index < navigation.length - 1 ? navigation[index + 1] : undefined;

  function share() {
    if (!row) return;
    const url = new URL(window.location.href);
    url.hash = `evidence=${rowKey(row)}`;
    window.history.replaceState(null, "", url);
    void copy("link", url.toString(), "Link copied.");
  }

  return (
    <Dialog.Root open={selected !== null} onOpenChange={(open) => { if (!open) onClose(); }}>
      <Dialog.Portal>
        <Dialog.Backdrop className="backdrop" />
        <Dialog.Viewport className="detail-viewport">
          <Dialog.Popup
            className="detail-dialog"
            initialFocus={closeRef}
            finalFocus={() => returnFocus.current?.isConnected ? returnFocus.current : true}
          >
            {row && (
              <>
                <header className="detail-header">
                  <div className="detail-heading">
                    <Dialog.Description className="detail-agent">
                      {agentName(row.agent)} <span className="numeric">{row.agent_version || "Version unknown"}</span>
                    </Dialog.Description>
                    <Dialog.Title className="detail-title">{checkTitle(row.check)}</Dialog.Title>
                  </div>
                  <div className="detail-controls">
                    <button type="button" className="icon-button" onClick={share} aria-label="Copy link" title="Copy link">
                      {copyState?.kind === "link" && copyState.ok ? <Check size={17} aria-hidden="true" /> : <Link2 size={17} aria-hidden="true" />}
                    </button>
                    <Dialog.Close ref={closeRef} className="icon-button" aria-label="Close result details">
                      <X size={19} aria-hidden="true" />
                    </Dialog.Close>
                  </div>
                </header>

                <div className="cross-agent" role="group" aria-label="Same check across agents">
                  {agents.map((agent) => {
                    const other = rows.find((item) => item.agent === agent && item.check === row.check);
                    if (!other) return null;
                    return (
                      <button type="button" key={agent} className="cross-agent-item"
                        aria-current={other.agent === row.agent ? "true" : undefined}
                        onClick={() => onSelect(other)}>
                        <span>{agentName(agent)}</span>
                        <VerdictBadge verdict={other.verdict} />
                      </button>
                    );
                  })}
                </div>

                <div className="detail-body" ref={bodyRef}>
                  <div className="detail-layout">
                    <div className="detail-finding">
                      <VerdictBadge verdict={row.verdict} />
                      <p>{finding(row)}</p>
                    </div>
                    <aside className="detail-aside">
                      {requirements[row.check] && (
                        <section>
                          <h3>Requirement</h3>
                          <p>{requirements[row.check]}</p>
                        </section>
                      )}
                      {guide && row.verdict !== "PASS" && (
                        <>
                          <section>
                            <h3>Impact</h3>
                            <p>{guide.impact}</p>
                          </section>
                          <section className="recommendation">
                            <h3>Workaround</h3>
                            <p>{guide.action}</p>
                          </section>
                        </>
                      )}
                      {row.reproduce && (
                        <details className="reproduce">
                          <summary>Reproduce</summary>
                          <code className="command" dir="ltr">{row.reproduce}</code>
                          <button type="button" className="button button-small"
                            onClick={() => void copy("command", row.reproduce ?? "", "Command copied.")}>
                            {copyState?.kind === "command" && copyState.ok ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}
                            {copyState?.kind === "command" && copyState.ok ? "Copied" : "Copy command"}
                          </button>
                        </details>
                      )}
                    </aside>
                    <div className="detail-evidence">
                      <Evidence key={rowKey(row)} row={row} />
                    </div>
                  </div>
                </div>

                <footer className="detail-footer">
                  <div className="copy-status" role="status">
                    {copyState && (
                      <>
                        {copyState.text}
                        {!copyState.ok && copyState.kind === "link" && <code className="command">{window.location.href}</code>}
                      </>
                    )}
                  </div>
                  {index >= 0 && (
                    <div className="detail-navigation" role="group" aria-label="Browse results">
                      <button type="button" className="icon-button" aria-label="Previous result" disabled={!previous} onClick={() => previous && onSelect(previous)}>
                        <ChevronLeft size={18} className="directional" aria-hidden="true" />
                      </button>
                      <span className="numeric">{index + 1} / {navigation.length}</span>
                      <button type="button" className="icon-button" aria-label="Next result" disabled={!next} onClick={() => next && onSelect(next)}>
                        <ChevronRight size={18} className="directional" aria-hidden="true" />
                      </button>
                    </div>
                  )}
                </footer>
              </>
            )}
          </Dialog.Popup>
        </Dialog.Viewport>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
