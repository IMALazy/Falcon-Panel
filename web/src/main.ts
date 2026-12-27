import "@fontsource-variable/figtree/wght.css";
import { mount } from "svelte";
import App from "./App.svelte";
import "./app.css";
import { ready } from "./lib/i18n.svelte";

await ready;
mount(App, { target: document.getElementById("app")! });
