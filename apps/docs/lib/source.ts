import { loader } from 'fumadocs-core/source';
import { defineDocs } from 'fumadocs-mdx/macro';
import { metaSchema, pageSchema } from 'fumadocs-core/source/schema';
import { z } from 'zod';

// content/ is written by scripts/sync-content.mjs from the repository's docs/ folder, which stays the only source.
const docs = defineDocs({
  dir: 'content',
  docs: { schema: pageSchema.extend({ source: z.string() }) },
  meta: { schema: metaSchema },
});

export const source = loader({
  baseUrl: '/',
  source: docs.toFumadocsSource(),
});
