import { useCallback, useEffect, useRef, type CSSProperties } from 'react';
import { Handle, Position, useUpdateNodeInternals, type Node, type NodeProps } from '@xyflow/react';
import { CheckIcon, CopyIcon } from 'lucide-react';
import type { FieldNodeData, InputNodeData, MeaningNodeData } from './expression-graph';

function MeaningNode({ data }: NodeProps<Node<MeaningNodeData, 'meaning'>>) {
  return (
    <div id="meaning" className={`cv-meaning ${data.stale ? 'is-stale' : ''}`} title={data.text}>
      <Handle type="target" position={Position.Bottom} id="in" className="cv-handle" />
      {data.text}
    </div>
  );
}

function InputNode({ id, data }: NodeProps<Node<InputNodeData, 'exprInput'>>) {
  const updateNodeInternals = useUpdateNodeInternals();
  const mirrorRef = useRef<HTMLDivElement>(null);
  const { inputRef, onChange, onKeyDown, onCaret, onCopy } = data.io;

  // Token handles move as you type; React Flow must re-read their positions or
  // the token wires keep pointing at where the tokens used to be.
  const xsKey = data.handleXs.join(',');
  useEffect(() => updateNodeInternals(id), [id, updateNodeInternals, xsKey, data.fontPx]);

  const syncScroll = useCallback(() => {
    if (mirrorRef.current && inputRef.current)
      mirrorRef.current.scrollLeft = inputRef.current.scrollLeft;
  }, [inputRef]);

  return (
    <div
      className={`cv-input nodrag nopan nowheel ${data.invalid ? 'is-invalid' : ''}`}
      style={{ '--cv-ifont': `${data.fontPx}px` } as CSSProperties}
    >
      <Handle type="source" position={Position.Top} id="reads" className="cv-handle" />
      <div className="cv-imirror" aria-hidden="true" ref={mirrorRef}>
        {data.expression === '' ? (
          <span className="cv-iplaceholder">* * * * *</span>
        ) : (
          data.tokens.map((tok, i) => {
            const bad = data.badSpans.some(([s, e]) => s < tok.end && e > tok.start);
            const prev = i === 0 ? 0 : (data.tokens[i - 1]?.end ?? 0);
            return (
              <span key={i}>
                {data.expression.slice(prev, tok.start)}
                <span
                  className={`tok ${data.caretToken === i ? 'is-active' : ''} ${bad ? 'is-bad' : ''}`}
                >
                  {tok.raw}
                </span>
              </span>
            );
          })
        )}
      </div>
      <input
        id="cron-expression-input"
        name="cron-expression"
        ref={inputRef}
        className="cv-ifield"
        value={data.expression}
        spellCheck={false}
        autoCapitalize="off"
        autoCorrect="off"
        aria-label="Cron expression"
        aria-describedby="meaning"
        aria-invalid={data.invalid}
        placeholder="* * * * *"
        onChange={onChange}
        onKeyDown={onKeyDown}
        onKeyUp={onCaret}
        onClick={onCaret}
        onSelect={onCaret}
        onFocus={onCaret}
        onScroll={syncScroll}
      />
      <button tabIndex={0} type="button" className="cv-icopy nodrag" onClick={onCopy}>
        {data.copied ? (
          <CheckIcon size={15} aria-hidden="true" />
        ) : (
          <CopyIcon size={15} aria-hidden="true" />
        )}
        <span className="sr-only">Copy expression</span>
      </button>
      {data.handleXs.map((x, i) => (
        <Handle
          key={i}
          type="source"
          position={Position.Bottom}
          id={`tok-${i}`}
          style={{ left: x }}
          className="cv-handle"
        />
      ))}
    </div>
  );
}

function FieldNode({ data }: NodeProps<Node<FieldNodeData, 'field'>>) {
  return (
    <button
      type="button"
      // A pointer shortcut, not unique functionality — the caret reaches the
      // same selection — so no tab stop per column.
      tabIndex={-1}
      className={`cv-f ${data.active ? 'is-active' : ''} ${data.invalid ? 'is-invalid' : ''}`}
      aria-label={`${data.label}: ${data.raw || 'empty'} — ${data.phrase}. Select this field.`}
    >
      <Handle type="target" position={Position.Top} id="from-input" className="cv-handle" />
      <span className="cv-f-slot">{data.slot}</span>
      <code className="cv-f-value">{data.raw || '—'}</code>
      <span className="cv-f-phrase">{data.phrase}</span>
      <Handle type="source" position={Position.Bottom} id="or" className="cv-handle" />
      <Handle type="target" position={Position.Bottom} id="or-in" className="cv-handle" />
    </button>
  );
}

/** The reading zone's three kinds of node: the sentence, the input, and a field column. */
export const nodeTypes = { meaning: MeaningNode, exprInput: InputNode, field: FieldNode };
