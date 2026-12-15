import { QuickStartIllustration } from './Illustrations';
import { QUICK_STARTS } from './quickStartData';
import { appLink } from './navLink';

export function QuickStarts() {
  return (
    <ul className="dash-quick" role="list">
      {QUICK_STARTS.map((start) => (
        <li key={start.id} className="dash-quick__item">
          <a
            className={`dash-quick__tile dash-accent--${start.accent}`}
            {...appLink(start.page, start.search)}
          >
            <span className="dash-quick__art">
              <QuickStartIllustration art={start.art} />
            </span>
            <span className="dash-quick__text">
              <span className="dash-quick__title">{start.title}</span>
              <span className="dash-quick__desc">{start.description}</span>
              <span className="dash-quick__size">{start.sizeHint}</span>
            </span>
          </a>
        </li>
      ))}
    </ul>
  );
}
