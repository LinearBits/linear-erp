import { startNewProject } from '../store/projectActions';
import { isNewProjectSearch, withoutNewProjectFlag } from './galleryState';

/**
 * Starts the new project a `?new=1` link asked for and takes the flag off the
 * address, so the next template joins that project rather than starting
 * another. False when the open project could not be saved and the user stayed.
 */
export function startRequestedProject(): boolean {
  const search = window.location.search;
  if (!isNewProjectSearch(search)) return true;
  if (!startNewProject()) return false;
  window.history.replaceState(
    window.history.state,
    '',
    `${window.location.pathname}${withoutNewProjectFlag(search)}${window.location.hash}`,
  );
  return true;
}
