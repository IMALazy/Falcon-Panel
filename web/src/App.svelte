<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, whenSignedOut, type User } from "./lib/api";
  import { go, notify, route, session, toast } from "./lib/app.svelte";
  import { t } from "./lib/i18n.svelte";
  import Ask from "./ui/Ask.svelte";
  import Falcon from "./ui/Falcon.svelte";
  import Account from "./views/Account.svelte";
  import Activity from "./views/Activity.svelte";
  import Login from "./views/Login.svelte";
  import Machines from "./views/Machines.svelte";
  import NewServer from "./views/NewServer.svelte";
  import Server from "./views/Server.svelte";
  import Servers from "./views/Servers.svelte";
  import Setup from "./views/Setup.svelte";
  import Users from "./views/Users.svelte";

  let ready = $state(false);
  let failed = $state("");
  const parts = $derived(route.path.split("?")[0].split("/").filter(Boolean));

  whenSignedOut(() => (session.user = null));

  async function load() {
    try {
      const b = await api<{ setup: boolean; user: User | null; sftp_port: number }>("GET", "/bootstrap");
      session.setup = b.setup;
      session.sftp = b.sftp_port;
      session.user = b.user;
      ready = true;
      failed = "";
    } catch (e) {
      failed = explain(e);
      setTimeout(load, 3000);
    }
  }
  onMount(load);

  async function logout() {
    try {
      await api("POST", "/logout");
      session.user = null;
      go("/");
    } catch (e) {
      notify(explain(e), true);
    }
  }
</script>

{#if !ready}
  <p class="page" role="status">{failed || t("app.loading")}</p>
{:else if session.setup}
  <Setup />
{:else if !session.user}
  <Login />
{:else}
  <header>
    <a class="home" href="#/"><Falcon /> <span>Falcon</span></a>
    <nav>
      <a href="#/" aria-current={!["account", "users", "activity", "machines"].includes(parts[0]) ? "page" : undefined}>{t("app.servers")}</a>
      {#if session.user.admin}
        <a href="#/machines" aria-current={parts[0] === "machines" ? "page" : undefined}>{t("app.machines")}</a>
        <a href="#/users" aria-current={parts[0] === "users" ? "page" : undefined}>{t("app.users")}</a>
        <a href="#/activity" aria-current={parts[0] === "activity" ? "page" : undefined}>{t("app.activity")}</a>
      {/if}
      <a href="#/account" aria-current={parts[0] === "account" ? "page" : undefined}>{t("app.account")}</a>
      <button class="link" onclick={logout}>{t("app.logout")}</button>
    </nav>
  </header>
  <main>
    {#if parts[0] === "account"}
      <Account />
    {:else if parts[0] === "machines" && session.user.admin}
      <Machines />
    {:else if parts[0] === "users" && session.user.admin}
      <Users />
    {:else if parts[0] === "activity" && session.user.admin}
      <Activity />
    {:else if parts[0] === "new"}
      <NewServer />
    {:else if parts[0] === "server" && parts[1]}
      {#key parts[1]}<Server id={parts[1]} tab={parts[2] ?? ""} />{/key}
    {:else}
      <Servers />
    {/if}
  </main>
{/if}

<Ask />
<div class="toast" role="status" aria-live="polite">
  {#if toast.text}<p class={{ bad: toast.bad }}>{toast.text}</p>{/if}
</div>

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem 1.5rem;
    width: min(100% - 2rem, 76rem);
    margin: 0 auto;
    padding: 1rem 0;
  }
  .home {
    display: flex;
    gap: 0.6rem;
    align-items: center;
    font-size: 1.2rem;
    font-weight: 800;
    text-decoration: none;
  }
  nav {
    display: flex;
    flex-wrap: wrap;
    gap: 0 1.4rem;
    align-items: center;
  }
  nav a,
  nav button {
    min-height: 44px;
    display: inline-flex;
    align-items: center;
    text-decoration: none;
  }
  nav a[aria-current] {
    font-weight: 700;
    background: linear-gradient(var(--ink) 0 0) bottom / 100% 3px no-repeat;
  }
  .toast {
    position: fixed;
    inset: auto 1rem 1rem;
    display: grid;
    justify-items: center;
    pointer-events: none;
    z-index: 5;
  }
  .toast p {
    max-width: 36rem;
    padding: 0.7rem 1.1rem;
    border-radius: 6px;
    background: var(--ink);
    color: var(--on-ink);
    font-weight: 600;
  }
  .toast .bad {
    background: #b51f1c;
    color: #fff;
  }
</style>
