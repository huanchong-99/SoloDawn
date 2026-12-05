<script lang="ts" module>
  // People are round and AIs are square (design notes, section 1). An AI's square holds the mark
  // of the vendor of its CLI: the paths of @lobehub/icons-static-svg 1.104.0 (MIT), unchanged; the
  // marks are trademarks of their owners and only name the products (design/icons/NOTICE.md).
  // OpenAI's is the single-colour version, which follows the text colour.
  const marks: Record<string, string> = {
    claude:
      '<path fill="#D97757" d="M4.709 15.955l4.72-2.647.08-.23-.08-.128H9.2l-.79-.048-2.698-.073-2.339-.097-2.266-.122-.571-.121L0 11.784l.055-.352.48-.321.686.06 1.52.103 2.278.158 1.652.097 2.449.255h.389l.055-.157-.134-.098-.103-.097-2.358-1.596-2.552-1.688-1.336-.972-.724-.491-.364-.462-.158-1.008.656-.722.881.06.225.061.893.686 1.908 1.476 2.491 1.833.365.304.145-.103.019-.073-.164-.274-1.355-2.446-1.446-2.49-.644-1.032-.17-.619a2.97 2.97 0 01-.104-.729L6.283.134 6.696 0l.996.134.42.364.62 1.414 1.002 2.229 1.555 3.03.456.898.243.832.091.255h.158V9.01l.128-1.706.237-2.095.23-2.695.08-.76.376-.91.747-.492.584.28.48.685-.067.444-.286 1.851-.559 2.903-.364 1.942h.212l.243-.242.985-1.306 1.652-2.064.73-.82.85-.904.547-.431h1.033l.76 1.129-.34 1.166-1.064 1.347-.881 1.142-1.264 1.7-.79 1.36.073.11.188-.02 2.856-.606 1.543-.28 1.841-.315.833.388.091.395-.328.807-1.969.486-2.309.462-3.439.813-.042.03.049.061 1.549.146.662.036h1.622l3.02.225.79.522.474.638-.079.485-1.215.62-1.64-.389-3.829-.91-1.312-.329h-.182v.11l1.093 1.068 2.006 1.81 2.509 2.33.127.578-.322.455-.34-.049-2.205-1.657-.851-.747-1.926-1.62h-.128v.17l.444.649 2.345 3.521.122 1.08-.17.353-.608.213-.668-.122-1.374-1.925-1.415-2.167-1.143-1.943-.14.08-.674 7.254-.316.37-.729.28-.607-.461-.322-.747.322-1.476.389-1.924.315-1.53.286-1.9.17-.632-.012-.042-.14.018-1.434 1.967-2.18 2.945-1.726 1.845-.414.164-.717-.37.067-.662.401-.589 2.388-3.036 1.44-1.882.93-1.086-.006-.158h-.055L4.132 18.56l-1.13.146-.487-.456.061-.746.231-.243 1.908-1.312-.006.006z"/>',
    codex:
      '<path fill="currentColor" fill-rule="evenodd" d="M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z"/>',
  };

  /** A hue for someone or something, the same wherever it is drawn. */
  export const hue = (id: string) =>
    [...id].reduce((sum, letter) => (sum * 31 + letter.charCodeAt(0)) % 360, 7);
</script>

<script lang="ts">
  import { accounts } from '../lib/account';

  /** With a `cli` it is an AI's square, with `group` the larger rounded square of a group, and
   *  otherwise a person's circle. `id` gives it its hue. A person's circle shows `image`, or the
   *  avatar of their account when they have one, in place of the initial. */
  let {
    id,
    name,
    cli,
    size,
    group = false,
    image,
  }: {
    id: string;
    name: string;
    cli?: string;
    size?: 'sm';
    group?: boolean;
    image?: string;
  } = $props();

  const mark = $derived(cli === undefined ? undefined : marks[cli]);
  const picture = $derived(
    cli !== undefined || group ? undefined : (image ?? accounts.known(id)?.avatar),
  );
  // The first letter or digit of the name: a name may open with a bracket or a quote.
  const initial = $derived(/[\p{L}\p{N}]/u.exec(name)?.[0].toUpperCase() ?? '?');
</script>

<span
  class="av"
  class:ai={cli !== undefined}
  class:sm={size === 'sm'}
  class:group
  style:--h={hue(id)}
  aria-hidden="true"
>
  {#if mark}
    <svg viewBox="0 0 24 24">{@html mark}</svg>
  {:else if picture}
    <!-- Drawn from the URL as given: the real back end must proxy account pictures or send data URIs. -->
    <img src={picture} alt="" />
  {:else}
    {initial}
  {/if}
</span>

<style>
  /* 36px in the main line and the side panel, 20px (`sm`) in a thread and inside a card; a part
     that wants another size sets --av or --av-sm. The tint is drawn from the hue: a pale ground
     and the initial in a darker shade of the same hue, 7:1 or more in both themes. */
  .av {
    --s: var(--av, 36px);
    display: inline-grid;
    place-items: center;
    flex: none;
    width: var(--s);
    height: var(--s);
    border-radius: 50%;
    background: light-dark(oklch(0.94 0.04 var(--h)), oklch(0.32 0.05 var(--h)));
    color: light-dark(oklch(0.42 0.09 var(--h)), oklch(0.86 0.07 var(--h)));
    font-size: calc(var(--s) * 0.4);
    font-weight: 600;
    line-height: 1;
  }
  /* The lifted colour behind a mark: the brand colours stand 3:1 or more on it, but for the
     Claude orange in the light theme, 2.9:1 (issues.md); the AI's name beside it says who it is. */
  .ai {
    border: 1px solid var(--line);
    border-radius: 30%;
    background: var(--raised);
  }
  svg {
    width: 58%;
    height: 58%;
  }
  /* An account's picture fills the circle; a hairline inside its edge keeps a pale picture
     apart from a pale page, and the tint behind it shows while it loads. */
  .av:has(img) {
    position: relative;
  }
  .av:has(img)::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1px light-dark(rgb(16 24 40 / 0.08), rgb(255 255 255 / 0.1));
    pointer-events: none;
  }
  img {
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }
  .sm {
    --s: var(--av-sm, 20px);
  }
  .group {
    --s: 44px;
    border-radius: 12px;
    font-size: 16px;
    font-weight: 500;
  }
  .group.sm {
    --s: 32px;
    border-radius: 9px;
    font-size: 13px;
  }
</style>
