import { type Component, createMemo } from 'solid-js';
import { encode } from 'uqr';

import { cn } from '~/lib/utils';

export type QrCodeProps = {
  value: string;
  label: string;
  class?: string;
};

// QR code en SVG, avec la marge de 4 modules de la norme. Modules noirs sur
// fond blanc : beaucoup de lecteurs ne lisent pas les QR codes inversés.
export const QrCode: Component<QrCodeProps> = (props) => {
  const qr = createMemo(() => encode(props.value, { ecc: 'M', border: 4 }));
  // Un rectangle par suite de modules noirs sur une ligne.
  const path = createMemo(() => {
    let d = '';
    for (const [y, row] of qr().data.entries()) {
      let x = 0;
      while (x < row.length) {
        if (!row[x]) {
          x += 1;
          continue;
        }
        const start = x;
        while (row[x]) x += 1;
        d += `M${start} ${y}h${x - start}v1h-${x - start}z`;
      }
    }
    return d;
  });

  return (
    <svg
      role="img"
      aria-label={props.label}
      viewBox={`0 0 ${qr().size} ${qr().size}`}
      shape-rendering="crispEdges"
      class={cn('bg-white', props.class)}
    >
      <path d={path()} class="fill-black" />
    </svg>
  );
};
