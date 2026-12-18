/**
 * #0780: the standalone post image fields — a /media/ JPEG or PNG path from
 * an upload, and its alt text. Pure helpers; the Svelte components stay thin.
 */
import type { PostImageChange } from './api';
import type { GuidePost } from './types';
import { MAX_COVER_ALT_CHARS } from './workshopAdmin';

/** Mirrors Go's guideposts imagePathPattern. */
export const POST_IMAGE_PATTERN = /^\/media\/[A-Za-z0-9][A-Za-z0-9._-]*\.(?:jpg|jpeg|png)$/;

/** The same limit as an event cover's alt text. */
export const MAX_IMAGE_ALT_CHARS = MAX_COVER_ALT_CHARS;

/** Whether path is an uploaded /media/ JPEG or PNG path. */
export function isPostImagePath(path: string): boolean {
  const p = path.trim();
  return p.length <= 255 && POST_IMAGE_PATTERN.test(p);
}

/** What is wrong with the image fields, or null when they are fine (or both empty). */
export function postImageProblem(path: string, alt: string): string | null {
  const p = path.trim();
  const a = alt.trim();
  if (p === '' && a === '') return null;
  if (p === '') return 'Add an image, or clear the description.';
  if (!isPostImagePath(p)) return 'The image must be an uploaded JPEG or PNG under /media/.';
  if (a === '') return "Describe the image for people who can't see it.";
  if ([...a].length > MAX_IMAGE_ALT_CHARS) return `Keep the description to ${MAX_IMAGE_ALT_CHARS} characters.`;
  return null;
}

/** The create request's image fields: none without an image. */
export function imageFields(path: string, alt: string): { image_path?: string; image_alt?: string } {
  if (path.trim() === '') return {};
  return { image_path: path.trim(), image_alt: alt.trim() };
}

/** The PATCH image change for an edited post, or undefined when nothing changed. */
export function imageChange(
  post: Pick<GuidePost, 'image_path' | 'image_alt'>,
  path: string,
  alt: string,
): PostImageChange | undefined {
  const p = path.trim();
  const a = alt.trim();
  const had = post.image_path ?? '';
  if (p === '') return had !== '' ? { clear_image: true } : undefined;
  if (p === had && a === (post.image_alt ?? '')) return undefined;
  return { image_path: p, image_alt: a };
}
