import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { appName, basePath, repoUrl } from './shared';

export function baseOptions(): BaseLayoutProps {
  return {
    nav: {
      title: (
        <span className="flex items-center gap-2 font-serif text-lg">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={`${basePath}/logo.svg`} alt="" width={22} height={22} />
          {appName}
        </span>
      ),
    },
    githubUrl: repoUrl,
  };
}
