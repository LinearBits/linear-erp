import {
  Suspense,
  useCallback,
  useMemo,
  useRef,
  useState,
  type ComponentType,
  type ReactNode,
} from 'react';
import { lazyOnce } from './lazyOnce';
import {
  LogicFlowContext,
  type LogicFlowApi,
  type LogicFlowDialogProps,
  type LogicFlowTarget,
} from './logicFlowContext';
import { PanelBoundary } from './PanelBoundary';

export type LogicFlowDialogLoader = () => Promise<{ default: ComponentType<LogicFlowDialogProps> }>;

/**
 * Mounts the shared Logic Flow & Decision Tree canvas dialog lazily behind
 * `loadDialog` (resolved through `shell/moduleRegistry.ts` so `apps/erp`
 * never imports `modules/automation/workflow` directly). Zero React Flow code
 * is loaded until a user clicks a decision, rule, tree, refusal, or workflow.
 */
export function LogicFlowHost({
  loadDialog,
  children,
}: {
  readonly loadDialog: LogicFlowDialogLoader;
  readonly children: ReactNode;
}) {
  const loaderKey = useRef({});
  const [stack, setStack] = useState<readonly LogicFlowTarget[]>([]);

  const openLogicFlow = useCallback((target: LogicFlowTarget) => {
    setStack([target]);
  }, []);

  const pushLogicFlow = useCallback((target: LogicFlowTarget) => {
    setStack((current) => [...current, target]);
  }, []);

  const popLogicFlow = useCallback(() => {
    setStack((current) => (current.length > 1 ? current.slice(0, -1) : []));
  }, []);

  const jumpLogicFlow = useCallback((index: number) => {
    setStack((current) => {
      if (index < 0 || index >= current.length) return current;
      return current.slice(0, index + 1);
    });
  }, []);

  const closeLogicFlow = useCallback(() => {
    setStack([]);
  }, []);

  const api = useMemo<LogicFlowApi>(
    () => ({
      available: true,
      openLogicFlow,
      pushLogicFlow,
      closeLogicFlow,
    }),
    [openLogicFlow, pushLogicFlow, closeLogicFlow],
  );

  const open = stack.length > 0;
  const Dialog = open ? lazyOnce(loaderKey.current, loadDialog) : null;

  return (
    <LogicFlowContext.Provider value={api}>
      {children}
      {open && Dialog && (
        <PanelBoundary
          what="the logic flow viewer"
          bare
          resetKeys={[stack.length, stack[stack.length - 1]?.kind, stack[stack.length - 1]?.id]}
        >
          <Suspense
            fallback={
              <span role="status" className="sr-only">
                Loading logic flow…
              </span>
            }
          >
            <Dialog
              stack={stack}
              onPush={pushLogicFlow}
              onPop={popLogicFlow}
              onJump={jumpLogicFlow}
              onClose={closeLogicFlow}
            />
          </Suspense>
        </PanelBoundary>
      )}
    </LogicFlowContext.Provider>
  );
}
