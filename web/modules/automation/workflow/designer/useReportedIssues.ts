import { useCallback, useMemo, useState, type RefObject } from 'react';
import { useModuleTitle } from '@erp/components/registryContext';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { issueWords, missingSettings } from '../lib/issueWords';
import type { WorkflowGraph, WorkflowNode } from '../lib/types';
import type { WorkflowIssue } from '../lib/workflowApi';

/**
 * What is wrong with the open workflow, by the names on this screen. The words
 * belong to the steps as they were when the server answered: they stay until
 * its next answer, as the problems do.
 */
export function useReportedIssues(
  first: readonly WorkflowIssue[],
  graphRef: RefObject<WorkflowGraph>,
) {
  const catalog = useAutomationCatalog().data;
  const appTitle = useModuleTitle();
  const [reported, setReported] = useState(() => ({
    issues: first,
    nodes: graphRef.current.nodes as readonly WorkflowNode[],
  }));

  const tell = useCallback(
    (issue: WorkflowIssue, nodes: readonly WorkflowNode[]): WorkflowIssue => ({
      ...issue,
      message: issueWords(
        issue,
        nodes.find(({ id }) => id === issue.nodeId),
        { catalog, appTitle },
      ),
    }),
    [appTitle, catalog],
  );

  /** Takes over what the server found, or keeps what is known; answers how much there is to do. */
  const report = useCallback(
    (found?: readonly WorkflowIssue[]): number => {
      const { nodes } = graphRef.current;
      setReported((known) => ({ issues: found ?? known.issues, nodes }));
      return (found ?? reported.issues).length + missingSettings(nodes, catalog).length;
    },
    [catalog, graphRef, reported.issues],
  );

  const issues = useMemo(
    () =>
      [...reported.issues, ...missingSettings(reported.nodes, catalog)].map((issue) =>
        tell(issue, reported.nodes),
      ),
    [catalog, reported, tell],
  );
  return { issues, report, tell } as const;
}
