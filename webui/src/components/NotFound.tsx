import { Compass } from 'lucide-react';
import { productName, useHost } from '../host';
import './NotFound.css';

interface NotFoundProps {
  /** The unknown pathname to echo back, so the user can see what was requested. */
  pathname: string;
  /** Where the "back to the app" action points (the app's mount root). */
  homeHref?: string;
}

/**
 * Shown instead of the workspace when the browser lands on a path the app
 * does not serve. The daemon's SPA fallback answers every unknown path with
 * index.html, so without this the user would see a normal-looking workspace
 * for a typo'd URL with no hint that the route is unknown.
 */
export function NotFound({ pathname, homeHref = '/' }: NotFoundProps): JSX.Element {
  const host = useHost();
  const name = productName(host);

  return (
    <div className="not-found" role="main" aria-labelledby="not-found-title" data-testid="not-found">
      <div className="not-found__card">
        <div className="not-found__icon" aria-hidden="true">
          <Compass size={32} />
        </div>
        <h1 className="not-found__title" id="not-found-title">
          Page not found
        </h1>
        <p className="not-found__body">
          There is nothing at <code className="not-found__path">{pathname}</code> in {name}.
        </p>
        <a className="not-found__home" href={homeHref}>
          Back to {name}
        </a>
      </div>
    </div>
  );
}
