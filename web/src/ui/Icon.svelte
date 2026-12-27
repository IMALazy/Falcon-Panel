<script lang="ts" module>
  const shapes = {
    user: "M10 9.5a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2.5 18.5c0-4 3.2-6 7.5-6s7.5 2 7.5 6",
    leave: "M8 2H3v16h5M7.5 10H18M14 5.5l4.5 4.5-4.5 4.5",
    gear: "M10 13a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM8.4 1.5h3.2l.5 2.4 1.6.9 2.3-.8 1.6 2.8-1.8 1.6v1.9l1.8 1.6-1.6 2.8-2.3-.8-1.6.9-.5 2.4H8.4l-.5-2.4-1.6-.9-2.3.8-1.6-2.8 1.8-1.6V8.4L2.4 6.8 4 4l2.3.8 1.6-.9z",
    close: "M4 4l12 12M16 4L4 16",
    down: "M4.5 7.5L10 13l5.5-5.5",
    more: "M10 4.5v.01M10 10v.01M10 15.5v.01",
  };
  export type Shape = keyof typeof shapes;
</script>

<script lang="ts">
  let { name, size = 20 }: { name: Shape; size?: number } = $props();
</script>

<svg viewBox="0 0 20 20" width={size} height={size} fill="none" stroke="currentColor" stroke-width={name === "more" ? 3 : 1.8} stroke-linecap={name === "more" ? "round" : "square"} stroke-linejoin="miter" aria-hidden="true"><path d={shapes[name]} /></svg>
