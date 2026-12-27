<script lang="ts" module>
  const shapes = {
    user: "M10 9.5a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2.5 18.5c0-4 3.2-6 7.5-6s7.5 2 7.5 6",
    leave: "M8 2H3v16h5M7.5 10H18M14 5.5l4.5 4.5-4.5 4.5",
    gear: "M10 13a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM8.4 1.5h3.2l.5 2.4 1.6.9 2.3-.8 1.6 2.8-1.8 1.6v1.9l1.8 1.6-1.6 2.8-2.3-.8-1.6.9-.5 2.4H8.4l-.5-2.4-1.6-.9-2.3.8-1.6-2.8 1.8-1.6V8.4L2.4 6.8 4 4l2.3.8 1.6-.9z",
    close: "M4 4l12 12M16 4L4 16",
    down: "M4.5 7.5L10 13l5.5-5.5",
    up: "M10 16.5V4M4.5 9.5L10 4l5.5 5.5",
    left: "M12.5 4.5L7 10l5.5 5.5",
    right: "M7.5 4.5L13 10l-5.5 5.5",
    copy: "M7 7h10.5v10.5H7zM3.5 13H2.5V2.5H13v1",
    check: "M3.5 10.5L8 15 16.5 5.5",
    search: "M13 13l5 5M14.5 8a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0z",
    undo: "M7 3L3 7l4 4M3.5 7H12a5 5 0 0 1 0 10H7",
    redo: "M13 3l4 4-4 4M16.5 7H8a5 5 0 0 0 0 10h5",
    wrap: "M2.5 4h15M2.5 10H15a3 3 0 0 1 0 6h-4M13 13l-3 3 3 3M2.5 16H6",
    plus: "M10 3v14M3 10h14",
    more: "M10 4.5v.01M10 10v.01M10 15.5v.01",
  };
  export type Shape = keyof typeof shapes;
</script>

<script lang="ts">
  let { name, size = 20 }: { name: Shape; size?: number } = $props();
</script>

<svg viewBox="0 0 20 20" width={size} height={size} fill="none" stroke="currentColor" stroke-width={name === "more" ? 3 : 1.8} stroke-linecap={name === "more" ? "round" : "square"} stroke-linejoin="miter" aria-hidden="true"><path d={shapes[name]} /></svg>
