import { describe, expect, it } from 'vitest';
import { imageChange, imageFields, isPostImagePath, MAX_IMAGE_ALT_CHARS, postImageProblem } from './postImage';

// #0780: the standalone post image fields.
describe('postImage', () => {
  it('accepts an uploaded /media/ JPEG or PNG path', () => {
    for (const p of ['/media/a.png', '/media/b-1.jpg', ' /media/c.jpeg ']) {
      expect(isPostImagePath(p)).toBe(true);
    }
    expect(postImageProblem('/media/a.png', 'A board')).toBeNull();
  });

  it('rejects paths outside /media/, other formats and dot segments', () => {
    for (const p of ['/assets/a.png', '/media/a.gif', '/media/../a.png', '/media/.a.png', 'https://x.test/a.png']) {
      expect(isPostImagePath(p)).toBe(false);
      expect(postImageProblem(p, 'a')).toBe('The image must be an uploaded JPEG or PNG under /media/.');
    }
    expect(isPostImagePath('/media/' + 'a'.repeat(250) + '.png')).toBe(false);
  });

  it('asks for alt text when an image is set', () => {
    expect(postImageProblem('/media/a.png', '  ')).toBe("Describe the image for people who can't see it.");
  });

  it('asks for an image when only alt text is set', () => {
    expect(postImageProblem('', 'A board')).toBe('Add an image, or clear the description.');
  });

  it('limits alt text to 1500 characters', () => {
    expect(MAX_IMAGE_ALT_CHARS).toBe(1500);
    expect(postImageProblem('/media/a.png', 'é'.repeat(1500))).toBeNull();
    expect(postImageProblem('/media/a.png', 'é'.repeat(1501))).toBe('Keep the description to 1500 characters.');
  });

  it('sends no image fields without an image', () => {
    expect(imageFields('', '')).toEqual({});
    expect(imageFields(' /media/a.png ', ' A ')).toEqual({ image_path: '/media/a.png', image_alt: 'A' });
  });

  it('reports no change when the image is unchanged', () => {
    expect(imageChange({ image_path: '/media/a.png', image_alt: 'A' }, '/media/a.png', 'A')).toBeUndefined();
    expect(imageChange({ image_path: null, image_alt: null }, '', '')).toBeUndefined();
    expect(imageChange({ image_path: '/media/a.png', image_alt: 'A' }, '/media/a.png', 'B')).toEqual({
      image_path: '/media/a.png',
      image_alt: 'B',
    });
  });

  it('clears the image when the path is emptied', () => {
    expect(imageChange({ image_path: '/media/a.png', image_alt: 'A' }, '', '')).toEqual({ clear_image: true });
  });
});
