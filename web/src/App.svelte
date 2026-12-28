<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, whenSignedOut, type User } from "./lib/api";
  import { go, notify, opened, route, session, SUPPORT, theme, themes } from "./lib/app.svelte";
  import { suggest, t, type Key } from "./lib/i18n.svelte";
  import { quietly } from "./lib/loading";
  import { menu, toggleMenu } from "./lib/menu.svelte";
  import Ask from "./ui/Ask.svelte";
  import Falcon from "./ui/Falcon.svelte";
  import Icon from "./ui/Icon.svelte";
  import Loading from "./ui/Loading.svelte";
  import Menu from "./ui/Menu.svelte";
  import Popup from "./ui/Popup.svelte";
  import Tabs from "./ui/Tabs.svelte";
  import Tip from "./ui/Tip.svelte";
  import Toast from "./ui/Toast.svelte";
  import Account from "./views/Account.svelte";
  import Activity from "./views/Activity.svelte";
  import Login from "./views/Login.svelte";
  import Machines from "./views/Machines.svelte";
  import Server from "./views/Server.svelte";
  import Servers from "./views/Servers.svelte";
  import Setup from "./views/Setup.svelte";
  import Users from "./views/Users.svelte";

  let ready = $state(false);
  let failed = $state("");
  let account = $state(false);
  const parts = $derived(route.path.split("?")[0].split("/").filter(Boolean));

  const here = $derived(["users", "activity", "machines"].find((x) => x === parts[0]) ?? "servers");
  const title = $derived(!ready ? "" : session.setup ? t("setup.title") : !session.user ? t("login.title") : opened.name ? opened.name : t(`app.${here}` as Key));

  whenSignedOut(() => (session.user = null));

  async function load() {
    try {
      const b = await api<{ version: string; language: string; setup: boolean; user: User | null; sftp_port: number }>("GET", "/bootstrap");
      await suggest(b.language);
      session.version = b.version;
      session.setup = b.setup;
      session.sftp = b.sftp_port;
      session.user = b.user;
      ready = true;
      failed = "";
    } catch (e) {
      failed = explain(e);
      setTimeout(() => quietly(load), 3000);
    }
  }
  onMount(load);

  // The menu leaves first, or it would hang there while the theme changes.
  const looks = (from: HTMLElement) =>
    toggleMenu(
      t("app.theme"),
      themes.map((v) => ({ label: t(`theme.${v}`), on: v === theme.value, run: () => setTimeout(() => (theme.value = v), 130) })),
      from,
    );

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

<svelte:head><title>{!title ? "Falcon" : title.includes("Falcon") ? title : `${title} · Falcon`}</title></svelte:head>

{#if !ready}
  <div class="page">{#if failed}<p role="status">{failed}</p>{:else}<Loading />{/if}</div>
{:else if session.setup}
  <Setup />
{:else if !session.user}
  <Login />
{:else}
  <header>
    <a class="home" href="#/"><Falcon /> <span>Falcon</span></a>
    <div class="menu">
      <Tabs
        label="Falcon"
        current={here}
        tabs={[
          { id: "servers", label: t("app.servers"), href: "#/" },
          ...(session.user.admin
            ? [
                { id: "machines", label: t("app.machines"), href: "#/machines" },
                { id: "users", label: t("app.users"), href: "#/users" },
                { id: "activity", label: t("app.activity"), href: "#/activity" },
              ]
            : []),
        ]}
      />
    </div>
    <div class="own">
      <a class="icon" href={SUPPORT} target="_blank" rel="noreferrer" aria-label={t("app.support")}><Icon name="heart" /></a>
      <button class="icon" aria-label={t("app.theme")} aria-haspopup="menu" aria-expanded={menu.now?.label === t("app.theme")} onclick={(e) => looks(e.currentTarget)}><Icon name={theme.dark ? "moon" : "sun"} /></button>
      <button class="icon" aria-label={t("app.account")} aria-haspopup="dialog" onclick={() => (account = true)}><Icon name="user" /></button>
      <button class="icon" aria-label={t("app.logout")} onclick={logout}><Icon name="leave" /></button>
    </div>
  </header>
  <main>
    {#if parts[0] === "machines" && session.user.admin}
      <Machines />
    {:else if parts[0] === "users" && session.user.admin}
      <Users />
    {:else if parts[0] === "activity" && session.user.admin}
      <Activity />
    {:else if parts[0] === "server" && parts[1]}
      {#key parts[1]}<Server id={parts[1]} tab={parts[2] ?? ""} />{/key}
    {:else}
      <Servers />
    {/if}
  </main>
  {#if account}<Popup title={t("account.title")} onclose={() => (account = false)}><Account /></Popup>{/if}
{/if}

<Ask />
<Menu />
<Tip />
<Toast />

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 1.5rem;
    width: min(100% - 2rem, 76rem);
    margin: 0 auto;
    padding: 1rem 0;
  }
  .home {
    display: flex;
    gap: 0.6rem;
    align-items: center;
    min-height: 44px;
    font-size: 1.2rem;
    font-weight: 800;
    text-decoration: none;
  }
  .menu {
    margin-left: auto;
  }
  .own {
    display: flex;
    margin-right: -0.6rem;
  }
  .menu :global(nav) {
    flex-wrap: wrap;
  }
  /* On a phone the pages get a line of their own, under the name. */
  @media (max-width: 640px) {
    header {
      padding: 0.5rem 0 0;
      gap: 0 1rem;
    }
    .menu {
      order: 1;
      flex: 1 0 100%;
    }
    .menu :global(nav) {
      gap: 0 1.1rem;
    }
    .own {
      margin-left: auto;
    }
  }
</style>
