<script lang="ts">
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { ReqRow } from '../../lib/proto';
  import { fill, stageTrack, stageWord } from './view';

  /** The five steps of a requirement as 4 px segments, the segment row of the task card: the
   *  words under them on a wide screen (`labels`), else the current stage in words beside them. */
  let { group, req, labels = false }: { group: Group; req: ReqRow; labels?: boolean } = $props();

  const track = $derived(stageTrack(group, req));
  const word = $derived(stageWord(req.stage));
</script>

<div
  class="track"
  class:labels
  role="img"
  aria-label={fill('board.steps', { stage: word }) +
    (track[0].mark === 'skip' ? ` · ${t('board.step.meeting')} ${t('board.step.skipped')}` : '')}
>
  {#each track as step (step.key)}
    <span class="step" data-s={step.mark}>
      <i></i>
      <small>
        {t(`board.step.${step.key}`)}{#if step.mark === 'skip'}
          · {t('board.step.skipped')}{/if}
      </small>
    </span>
  {/each}
  <b>{word}</b>
</div>

<style>
  .track {
    display: flex;
    align-items: center;
    gap: 2px;
    min-width: 0;
  }
  .step {
    flex: 1;
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  /* A segment fills from the left when its step is reached; a meeting that was not held is
     hollow. The words say the stage, so colour is not its only carrier. */
  i {
    position: relative;
    height: 4px;
    border-radius: 2px;
    background: var(--surface-3);
    overflow: hidden;
  }
  i::before {
    content: '';
    position: absolute;
    inset: 0;
    background: var(--fill, transparent);
    transform: scaleX(0);
    transform-origin: left;
    transition: transform var(--dur-3) var(--ease-out);
  }
  [data-s] i::before {
    transform: none;
  }
  [data-s='done'] {
    --fill: var(--ok);
  }
  [data-s='now'] {
    --fill: var(--sky);
  }
  [data-s='skip'] i {
    background: none;
    box-shadow: inset 0 0 0 1px var(--line-strong);
  }
  small {
    display: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  [data-s='now'] small {
    color: var(--text);
    font-weight: 500;
  }
  b {
    margin-left: 10px;
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
    white-space: nowrap;
  }
  /* From 768 px a section's track has its words under the segments and no word beside them. */
  @media (min-width: 768px) {
    .labels {
      align-items: start;
    }
    .labels small {
      display: block;
    }
    .labels b {
      display: none;
    }
  }
</style>
