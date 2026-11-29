<script lang="ts">
  import Icon from '../Icon.svelte';

  /** What the home said when it refused a change of the board: its message, or else its code,
   *  in `--danger` with the alert glyph. */
  let { text, id }: { text: string; id?: string } = $props();
</script>

<p class="refusal" {id} role="alert"><Icon name="alert" sm />{text}</p>

<style>
  .refusal {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--danger);
    font-size: var(--fs-sm);
  }
  .refusal :global(.i) {
    flex: none;
    margin-top: 2px;
  }
</style>
