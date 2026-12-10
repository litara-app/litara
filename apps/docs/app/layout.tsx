import type { Metadata } from 'next';
import { Provider } from '@/components/provider';
import { basePath } from '@/lib/shared';
import './global.css';

export const metadata: Metadata = {
  title: { template: '%s · Litara docs', default: 'Litara docs' },
  description: 'How to run and use Litara 2.0, a self-hosted library for ebooks, comics, audiobooks and podcasts.',
  icons: { icon: `${basePath}/logo.svg` },
};

export default function Layout({ children }: LayoutProps<'/'>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className="flex flex-col min-h-screen">
        <Provider>{children}</Provider>
      </body>
    </html>
  );
}
