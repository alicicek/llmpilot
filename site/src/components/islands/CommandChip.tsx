import * as React from "react";

/** A terminal command shown verbatim with a copy button. The state change is
 *  the button's own label: no toast. */
export default function CommandChip({ command }: { command: string }) {
  const [copied, setCopied] = React.useState(false);
  const timer = React.useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => setCopied(false), 1600);
    } catch {
      /* clipboard blocked: the command is visible to select by hand */
    }
  };

  React.useEffect(() => () => clearTimeout(timer.current), []);

  return (
    <div className="inline-flex max-w-full items-stretch overflow-hidden rounded-lg border border-hair bg-white">
      <code
        className="overflow-x-auto whitespace-nowrap px-3.5 py-2.5 font-mono text-text max-[760px]:whitespace-normal max-[760px]:[overflow-wrap:anywhere]"
        style={{ fontSize: "13px", lineHeight: "20px" }}
      >
        <span className="select-none text-ter">$ </span>
        {command}
      </code>
      <button
        type="button"
        onClick={copy}
        aria-label="Copy the Homebrew command"
        className="ring-in min-w-[68px] border-l border-hair px-3.5 text-[13px] font-medium text-text transition-colors duration-150 hover:bg-secondary"
      >
        {copied ? "Copied" : "Copy"}
      </button>
      <span className="sr-only" role="status">
        {copied ? "Copied" : ""}
      </span>
    </div>
  );
}
