import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { currentAccountScope } from '@erp-platform/api/session';
import { useErpSession } from '@erp/hooks/useErpSession';
import { docEntry } from '../lib/catalogIndex';
import {
  readDocBookmarks,
  subscribeDocBookmarksCloudHydration,
  toggleDocBookmark,
} from '../lib/knowledgeBridge';
import { docsPaths } from '../lib/paths';
import { ROW_FOCUS, ROW_LIST, ROW_PAD } from './rows';

export function SavedDocs() {
  useErpSession();
  return <SavedList key={currentAccountScope()} />;
}

function SavedList() {
  const [saved, setSaved] = useState(() => readDocBookmarks());
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('recent');
  const [removed, setRemoved] = useState('');
  useEffect(() => subscribeDocBookmarksCloudHydration(() => setSaved(readDocBookmarks())), []);
  const bookmarks = Array.from(saved)
    .reverse()
    .flatMap((id) => {
      const doc = docEntry(id);
      return doc ? [doc] : [];
    });
  if (!bookmarks.length && !removed) return null;
  const term = query.trim().toLowerCase();
  const visible = bookmarks.filter(
    (doc) => doc.title.toLowerCase().includes(term) || doc.id.toLowerCase().includes(term),
  );
  if (sort === 'title') visible.sort((a, b) => a.title.localeCompare(b.title));
  const change = (id: string, restore: boolean) => {
    if (readDocBookmarks().has(id) !== restore) toggleDocBookmark(id);
    setSaved(readDocBookmarks());
    setRemoved(restore ? '' : id);
  };
  return (
    <ErpSection title="Saved docs" count={bookmarks.length} landmark>
      <ErpToolbar
        label="Saved docs filters"
        start={
          <>
            <SearchField
              label="Find saved docs"
              placeholder="Title or path"
              value={query}
              onChange={setQuery}
            />
            <select
              aria-label="Sort saved docs"
              className={cn(INPUT_CLS, 'w-auto')}
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            >
              <option value="recent">Recently saved</option>
              <option value="title">Title A–Z</option>
            </select>
          </>
        }
      />
      {removed && (
        <div
          role="status"
          className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 p-3 text-ink2')}
        >
          Removed {docEntry(removed)?.title}
          <Btn variant="quiet" onClick={() => change(removed, true)}>
            Undo
          </Btn>
        </div>
      )}
      {visible.length > 0 ? (
        <ul className={ROW_LIST} aria-label="Saved docs">
          {visible.map((doc) => (
            <li key={doc.id} className={cn(ROW_PAD, 'flex items-center justify-between gap-2')}>
              <Link
                className={cn(ROW_FOCUS, 'min-w-0 text-ink hover:underline')}
                to={docsPaths.doc(doc.id)}
              >
                {doc.title}
              </Link>
              <Btn
                variant="quiet"
                size="sm"
                aria-label={`Remove ${doc.title} from saved docs`}
                onClick={() => change(doc.id, false)}
              >
                Remove
              </Btn>
            </li>
          ))}
        </ul>
      ) : bookmarks.length > 0 ? (
        <div className="flex items-center gap-2 p-3">
          No matching saved docs
          <Btn variant="quiet" onClick={() => setQuery('')}>
            Clear search
          </Btn>
        </div>
      ) : null}
    </ErpSection>
  );
}
