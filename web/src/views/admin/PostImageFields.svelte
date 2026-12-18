<!--
  #0780: a standalone post's image — pick an uploaded /media/ path or upload
  one, describe it, or remove it. Markup only; the checks are in
  lib/postImage.ts.
-->
<script lang="ts">
  import Button from '../../lib/Button.svelte';
  import { mediaUpload } from '../../lib/api';
  import { precheckFile, messageForPrecheckReason, messageForUploadError } from '../../lib/media';
  import { isPostImagePath, MAX_IMAGE_ALT_CHARS } from '../../lib/postImage';

  interface Props {
    path: string;
    alt: string;
    disabled: boolean;
    idPrefix: string;
  }
  let { path = $bindable(), alt = $bindable(), disabled, idPrefix }: Props = $props();

  let uploading = $state(false);
  let uploadError = $state<string | null>(null);

  async function handleFileChange(e: Event): Promise<void> {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0] ?? null;
    if (!file) return;
    uploadError = null;
    const pre = precheckFile(file);
    if (!pre.ok) {
      uploadError = messageForPrecheckReason(pre.reason!);
      input.value = '';
      return;
    }
    uploading = true;
    try {
      const result = await mediaUpload(file);
      path = result.path;
      alt = ''; // the old description is for the old picture
    } catch (err) {
      uploadError = messageForUploadError(err);
    } finally {
      uploading = false;
      input.value = '';
    }
  }
</script>

<div class="post-image">
  <label for={`${idPrefix}-image-path`}>Image (optional, /media/… path)</label>
  <input id={`${idPrefix}-image-path`} type="text" bind:value={path} {disabled} placeholder="/media/…" />
  <label for={`${idPrefix}-image-file`}>Upload an image</label>
  <input
    id={`${idPrefix}-image-file`}
    type="file"
    accept=".jpg,.jpeg,.png,image/jpeg,image/png"
    disabled={disabled || uploading}
    onchange={handleFileChange}
  />
  <span class="text-muted" role="status">{uploading ? 'Uploading…' : ''}</span>
  {#if uploadError}
    <p class="text-error" role="alert">{uploadError}</p>
  {/if}
  <label for={`${idPrefix}-image-alt`}>Image description (alt text)</label>
  <textarea id={`${idPrefix}-image-alt`} rows="2" bind:value={alt} maxlength={MAX_IMAGE_ALT_CHARS} {disabled}></textarea>
  {#if path.trim() !== ''}
    <div>
      <Button onclick={() => { path = ''; alt = ''; }} {disabled}>Remove image</Button>
    </div>
  {/if}
  {#if isPostImagePath(path)}
    <img class="preview" src={path} {alt} width="160" loading="lazy" />
  {/if}
  <p class="note">
    Bluesky shows it under the post, or as the link card's picture when there is a link; Mastodon
    attaches it. Discord posts go out without it. Keep it under 1 MB.
  </p>
</div>

<style>
  .post-image {
    display: grid;
    gap: var(--space-1);
  }
  .preview {
    max-width: 160px;
    height: auto;
    border-radius: var(--radius);
  }
  .note {
    color: var(--text-muted);
    margin: 0;
  }
</style>
