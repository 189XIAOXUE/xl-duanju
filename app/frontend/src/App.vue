<script lang="ts" setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'

interface AppInfo {
  name: string
  version: string
  dataDir: string
  updateSource: string
  repo: string
  localService: string
  deviceId: string
}
interface Episode {
  vid: string
  title: string
  cover: string
  duration: number
  index: number
  vidIndex: number
}
interface Drama {
  seriesId: string
  title: string
  intro: string
  cover: string
  colorHex: string
  episodeCount: number
  playCount: number
  firstVid: string
  episodes: Episode[]
  videoId: string
  duration: number
  videoCover: string
}
interface HistoryRecord {
  seriesId: string
  videoId: string
  title: string
  cover: string
  position: number
  duration: number
  updatedAt: number
}
interface Settings {
  dataDir: string
  updateSource: string
  repo: string
  quality: string
  speed: number
  volume: number
  theme: string
  proxyUrl: string
  autoNext: boolean
  prefetch: boolean
  danmaku: boolean
  miniMode: boolean
  alwaysOnTop: boolean
  playEngine: string
  layout: string
  upstreamCdp: string
  prefetchSize: number
}
interface PlayQuality { name: string; width: number; height: number; codec: string; url: string }
interface PlayResult {
  videoId: string
  duration: number
  qualities: PlayQuality[]
  default: string
  resumeSec: number
  engine: string
  localBase: string
  upstream: string
}

const B = () => (window as any).go?.main?.App

const info = ref<AppInfo | null>(null)
const settings = ref<Settings | null>(null)
const status = ref('正在连接播放服务…')
const view = ref<'player' | 'discover' | 'rank' | 'history' | 'settings'>('player')
const drawer = ref<'episodes' | 'source' | ''>('')
const searchOpen = ref(false)
const keyword = ref('')
const dramas = ref<Drama[]>([])
const ranked = ref<Drama[]>([])
const active = ref<Drama | null>(null)
const currentEp = ref(0)
const history = ref<HistoryRecord[]>([])
const favorites = ref<string[]>([])
const liked = ref<string[]>([])
const loading = ref(false)
const errorMsg = ref('')
const sourceInput = ref('')
const playing = ref(false)
const currentTime = ref(0)
const duration = ref(0)
const speed = ref(1)
const volume = ref(80)
const danmakuOn = ref(true)
const autoNext = ref(true)
const controlsHidden = ref(false)
const quality = ref('1080p')
const playEngine = ref('custom')
const layout = ref('portrait')
const playResult = ref<PlayResult | null>(null)
const hasVideo = ref(false)
const upstreamOk = ref(false)
const heartBurst = ref(false)
const toast = ref('')
const updateInfo = ref<Record<string, any> | null>(null)
const videoEl = ref<HTMLVideoElement | null>(null)
const petalStyle = (i: number) => ({
  left: `${(i * 17 + 9) % 96}%`,
  animationDelay: `${(i * 1.3) % 9}s`,
  animationDuration: `${9 + (i % 5) * 2}s`,
  opacity: 0.35 + (i % 4) * 0.12,
})

const currentVideo = computed<Episode | null>(() => {
  if (!active.value || !active.value.episodes.length) return null
  return active.value.episodes[currentEp.value] ?? null
})
const filtered = computed(() => {
  const kw = keyword.value.trim()
  if (!kw) return dramas.value
  return dramas.value.filter(d => d.title.includes(kw) || d.intro.includes(kw))
})

let hideTimer: number | undefined
let toastTimer: number | undefined

function notify(msg: string) {
  toast.value = msg
  window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => { toast.value = '' }, 2200)
}
function showControls() {
  controlsHidden.value = false
  window.clearTimeout(hideTimer)
  hideTimer = window.setTimeout(() => {
    if (playing.value && view.value === 'player' && !drawer.value && !searchOpen.value) controlsHidden.value = true
  }, 3200)
}

async function boot() {
  const b = B()
  if (!b) { status.value = 'Wails 绑定未就绪'; return }
  try {
    info.value = await b.AppInfo()
    settings.value = await b.Settings()
    speed.value = settings.value?.speed ?? 1
    volume.value = settings.value?.volume ?? 80
    danmakuOn.value = settings.value?.danmaku ?? true
    autoNext.value = settings.value?.autoNext ?? true
    quality.value = settings.value?.quality ?? '1080p'
    playEngine.value = settings.value?.playEngine ?? 'custom'
    layout.value = settings.value?.layout ?? 'portrait'
    try { upstreamOk.value = Boolean((await b.UpstreamStatus())?.reachable) } catch {}
    status.value = await b.Status()
    await Promise.all([loadDiscover(), loadHistory(), loadFavorites()])
    if (active.value) await playEpisode(0, true)
  } catch (e: any) {
    errorMsg.value = String(e?.message || e)
  }
}

async function checkUpdate() {
  try {
    updateInfo.value = await B().CheckUpdate()
    notify(updateInfo.value?.hasUpdate ? `发现新版本 v${updateInfo.value?.latestVersion}` : '已是最新版本')
  } catch (e: any) {
    notify('检查更新失败：' + String(e?.message || e))
  }
}

async function loadDiscover() {
  loading.value = true
  errorMsg.value = ''
  try {
    dramas.value = (await B().Recommend('7294257141911650341', '')) || []
    if (!active.value && dramas.value.length) active.value = dramas.value[0]
    ranked.value = (await B().Rank()) || dramas.value
  } catch (e: any) {
    errorMsg.value = '推荐加载失败：' + String(e?.message || e)
  } finally {
    loading.value = false
  }
}
async function loadHistory() {
  try { history.value = (await B().LocalHistory()) || [] } catch {}
}
async function loadFavorites() {
  try {
    const [fav, likedRows] = await Promise.all([B().Favorites(), B().LocalHistory()])
    favorites.value = (fav || []).map((x: HistoryRecord) => x.seriesId)
    void likedRows
  } catch {}
}
async function loadLiked(vid: string) {
  try { liked.value = (await B().IsLiked(vid)) ? [vid] : [] } catch {}
}

function isFav(id: string) { return favorites.value.includes(id) }
function isLiked(id: string) { return liked.value.includes(id) }

async function selectDrama(d: Drama, goPlayer = true) {
  active.value = d
  currentEp.value = 0
  sourceInput.value = ''
  if (videoEl.value) {
    videoEl.value.pause()
    videoEl.value.removeAttribute('src')
    videoEl.value.load()
  }
  playing.value = false
  hasVideo.value = false
  currentTime.value = 0
  duration.value = 0
  if (goPlayer) view.value = 'player'
  showControls()
  if (currentVideo.value) await playEpisode(0, true)
}

function pickQualityUrl(pi: PlayResult, name: string): string {
  const found = pi.qualities.find(q => q.name === name)
  return (found || pi.qualities.find(q => q.name === pi.default) || pi.qualities[0])?.url || ''
}

async function applyVideoSource(url: string, resume = 0, autoplay = true) {
  if (!videoEl.value || !url) return
  const v = videoEl.value
  hasVideo.value = false
  v.removeAttribute('poster')
  v.src = url
  v.playbackRate = speed.value
  v.volume = volume.value / 100
  v.load()
  if (resume > 0) {
    v.addEventListener('loadedmetadata', () => {
      if (videoEl.value && resume < (videoEl.value.duration || Infinity) - 1) {
        videoEl.value.currentTime = resume
      }
    }, { once: true })
  }
  if (autoplay) {
    try {
      await v.play()
    } catch {
      v.muted = true
      try {
        await v.play()
        v.muted = false
        v.volume = volume.value / 100
      } catch (e: any) {
        errorMsg.value = '自动播放被拦截，点击播放按钮继续：' + String(e?.message || e)
      }
    }
  }
}
function onLoadedData() {
  errorMsg.value = ''
  hasVideo.value = true
  playing.value = Boolean(videoEl.value && !videoEl.value.paused)
  duration.value = videoEl.value?.duration || 0
  showControls()
}
function onVideoError() {
  const v = videoEl.value
  const code = v?.error?.code || 0
  hasVideo.value = false
  playing.value = false
  const desc = code === 1 ? '加载被中止' : code === 2 ? '网络错误' : code === 3 ? '解码失败' : code === 4 ? '媒体源不可用或格式不支持' : '视频加载失败'
  const msg = `${desc}（MediaError ${code}）· ${String(v?.currentSrc || '').slice(0, 90)}`
  errorMsg.value = msg
  notify(msg)
  status.value = msg
  if (quality.value !== '720p' && playResult.value) {
    setQuality('720p')
  }
}

async function waitTranscode(url: string, base: string) {
  let src = ''
  try { src = new URL(url, window.location.href).searchParams.get('u') || '' } catch { return }
  if (!src || !base) return
  const statusUrl = `${base}/transcode/status?u=${encodeURIComponent(src)}`
  for (let i = 0; i < 6; i++) {
    try {
      const r = await fetch(statusUrl)
      const j = await r.json()
      if (j?.ffmpeg === '') {
        errorMsg.value = '未找到 ffmpeg.exe，无法转码 HEVC，请在设置切换原生接口'
        return
      }
      if (j?.streamReady || j?.ready) return
    } catch {}
    await new Promise(res => window.setTimeout(res, 200))
  }
}

async function playEpisode(idx: number, autoplay = true) {
  if (!active.value) return
  const clamped = Math.max(0, Math.min(active.value.episodes.length - 1, idx))
  currentEp.value = clamped
  const ep = active.value.episodes[clamped]
  if (!ep) return
  await loadLiked(ep.vid)
  try {
    const pi: PlayResult = await B().PlayInfo(active.value.seriesId, ep.vid)
    playResult.value = pi
    currentTime.value = Number(pi?.resumeSec || 0)
    duration.value = Number(pi?.duration || 0)
    status.value = `${active.value.title} · 第 ${clamped + 1} 集 · ${pi.engine === 'custom' ? '自研流畅引擎' : '原生上游接口'} · ${pi.qualities.length} 档画质`
    if (sourceInput.value.trim()) {
      const proxied = await B().StreamURL(sourceInput.value.trim())
      await applyVideoSource(proxied, 0, autoplay)
    } else {
      const src = pickQualityUrl(pi, quality.value)
      if (src.includes('/transcode?u=')) {
        notify('自研流式引擎 · 边下边播 HEVC → H.264')
        await waitTranscode(src, String(pi?.localBase || ''))
      }
      await applyVideoSource(src, Number(pi?.resumeSec || 0), autoplay)
    }
  } catch (e: any) {
    status.value = '播放接口暂不可用：' + String(e?.message || e)
    errorMsg.value = '上游桥接未就绪时，可在「源」中粘贴签名源直连播放'
  }
  const next = active.value?.episodes[clamped + 1]
  if (next && playEngine.value === 'custom') {
    B().PlayInfo(active.value!.seriesId, next.vid).catch(() => {})
  }
  showControls()
}

async function switchEngine(engine: string) {
  playEngine.value = engine
  await B().SetPlayEngine(engine)
  notify(engine === 'custom' ? '已切换：自研播放接口（预加载+Range缓存）' : '已切换：原生接口（上游）')
  if (active.value) await playEpisode(currentEp.value, playing.value)
}

async function switchLayout(next?: string) {
  const target = next || (layout.value === 'landscape' ? 'portrait' : 'landscape')
  layout.value = target
  await B().SetLayout(target)
  notify(target === 'landscape' ? '沉浸式横屏已开启' : '竖屏刷剧模式')
}

async function playCustomSource() {
  if (!sourceInput.value.trim()) return
  const proxied = await B().StreamURL(sourceInput.value.trim())
  if (videoEl.value) {
    videoEl.value.src = proxied
    videoEl.value.playbackRate = speed.value
    videoEl.value.volume = volume.value / 100
    playing.value = true
    await videoEl.value.play().catch((e: any) => { errorMsg.value = String(e?.message || e) })
    view.value = 'player'
    drawer.value = ''
  }
}

async function toggleLike() {
  const ep = currentVideo.value
  if (!ep) return
  const on = !isLiked(ep.vid)
  await B().SetLike(ep.vid, on)
  liked.value = on ? [ep.vid] : []
  if (on) {
    heartBurst.value = true
    window.setTimeout(() => { heartBurst.value = false }, 700)
    notify('已点赞这一集')
  }
}
async function toggleFav() {
  if (!active.value) return
  const on = !isFav(active.value.seriesId)
  await B().SetFavorite(active.value.seriesId, active.value.title, active.value.cover, on)
  await loadFavorites()
  notify(on ? '已加入收藏夹' : '已取消收藏')
}
async function shareSeries() {
  if (!active.value) return
  const text = `${active.value.title} · XL短剧 (${active.value.seriesId})`
  try { await navigator.clipboard.writeText(text); notify('分享信息已复制') } catch { notify(text) }
}

function onTimeUpdate() {
  const v = videoEl.value
  if (!v) return
  currentTime.value = v.currentTime
  duration.value = v.duration || 0
  if (active.value && currentVideo.value && Math.floor(currentTime.value) % 5 === 0) {
    B().SaveProgress(active.value.seriesId, currentVideo.value.vid, active.value.title, active.value.cover,
      Math.floor(currentTime.value), Math.floor(duration.value)).catch(() => {})
  }
}
function onEnded() {
  playing.value = false
  if (autoNext.value && active.value && currentEp.value + 1 < active.value.episodes.length) {
    playEpisode(currentEp.value + 1)
  }
}
function togglePlay() {
  const v = videoEl.value
  if (!v) return
  if (v.paused) { v.play().catch(() => {}); playing.value = true } else { v.pause(); playing.value = false }
  showControls()
}
function seek(sec: number) {
  if (videoEl.value) videoEl.value.currentTime = Math.max(0, Math.min(duration.value || 0, sec))
}
function setSpeed(v: number) {
  speed.value = v
  if (videoEl.value) videoEl.value.playbackRate = v
  B().UpdateSettings({ speed: v })
  notify(`倍速 ${v}x`)
}
function setVolume(v: number) {
  volume.value = v
  if (videoEl.value) videoEl.value.volume = v / 100
  B().UpdateSettings({ volume: v })
}
async function setQuality(q: string) {
  quality.value = q
  B().UpdateSettings({ quality: q })
  if (playResult.value) {
    const u = pickQualityUrl(playResult.value, q)
    const t = videoEl.value?.currentTime || 0
    if (u.includes('/transcode?u=')) {
      notify('自研流式引擎 · 边下边播 HEVC → H.264')
      await waitTranscode(u, String(playResult.value?.localBase || ''))
    }
    await applyVideoSource(u, t, playing.value)
  }
  notify(`清晰度 ${q}`)
}
function setDanmaku(on: boolean) {
  danmakuOn.value = on
  B().UpdateSettings({ danmaku: on })
}
function setAutoNext(on: boolean) {
  autoNext.value = on
  B().UpdateSettings({ autoNext: on })
}
async function miniMode() {
  const r = await B().ToggleMiniMode()
  notify(r?.miniMode ? '小窗置顶已开启' : '已恢复竖屏窗口')
}
async function fullscreen() {
  const r = await B().ToggleFullscreen()
  notify(r === 'fullscreen' ? '全屏播放' : '退出全屏')
}
function fmt(sec: number) {
  const s = Math.max(0, Math.floor(sec))
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}
function fmtCount(n: number) {
  if (n >= 100000000) return (n / 100000000).toFixed(1) + '亿'
  if (n >= 10000) return (n / 10000).toFixed(1) + '万'
  return String(n)
}
function onWheel(e: WheelEvent) {
  if (view.value !== 'player' || drawer.value) return
  if (Math.abs(e.deltaY) < 18) return
  playEpisode(currentEp.value + (e.deltaY > 0 ? 1 : -1))
}
function onKey(e: KeyboardEvent) {
  if ((e.target as HTMLElement)?.tagName === 'INPUT') return
  showControls()
  if (e.key === ' ') { e.preventDefault(); togglePlay() }
  else if (e.key === 'ArrowRight') seek(currentTime.value + 10)
  else if (e.key === 'ArrowLeft') seek(currentTime.value - 10)
  else if (e.key === 'ArrowDown') playEpisode(currentEp.value + 1)
  else if (e.key === 'ArrowUp') playEpisode(currentEp.value - 1)
  else if (e.key === 'f' || e.key === 'F') fullscreen()
  else if (e.key === 'm' || e.key === 'M') miniMode()
  else if (e.key === 'd' || e.key === 'D') setDanmaku(!danmakuOn.value)
  else if (e.key === 'r' || e.key === 'R') switchLayout()
  else if (e.key === 'Escape') { drawer.value = ''; searchOpen.value = false }
}

onMounted(() => { boot(); window.addEventListener('keydown', onKey) })
onUnmounted(() => { window.removeEventListener('keydown', onKey); window.clearTimeout(hideTimer); window.clearTimeout(toastTimer) })
</script>

<template>
  <div class="anime-shell" :class="{ landscape: layout === 'landscape' }" @mousemove="showControls">
    <div class="petals" aria-hidden="true">
      <span v-for="i in 10" :key="i" class="petal" :style="petalStyle(i)"></span>
    </div>

    <header class="top-nav">
      <div class="brand" @click="view = 'player'">
        <svg class="ico star" viewBox="0 0 24 24"><path d="M12 2l2.4 6.6L21 11l-6.6 2.4L12 20l-2.4-6.6L3 11l6.6-2.4z"/></svg>
        <span>XL短剧</span>
        <em class="brand-tag">二次元</em>
      </div>
      <div class="nav-pills">
        <button :class="{ on: view === 'player' }" @click="view = 'player'; showControls()">播放</button>
        <button :class="{ on: view === 'discover' }" @click="view = 'discover'">发现</button>
        <button :class="{ on: view === 'rank' }" @click="view = 'rank'">榜单</button>
        <button :class="{ on: view === 'history' }" @click="view = 'history'; loadHistory()">历史</button>
        <button :class="{ on: view === 'settings' }" @click="view = 'settings'">设置</button>
      </div>
      <button class="pill-icon" title="搜索" @click="searchOpen = !searchOpen">
        <svg class="ico" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="M16 16l5 5"/></svg>
      </button>
    </header>

    <div v-if="searchOpen" class="search-bar">
      <input v-model="keyword" placeholder="搜索剧名、简介…" autofocus />
      <button @click="searchOpen = false; keyword = ''">关闭</button>
    </div>
    <div v-if="errorMsg" class="err">{{ errorMsg }}</div>
    <div v-if="toast" class="toast">{{ toast }}</div>

    <section v-if="view === 'player'" class="player-view">
      <div class="stage" :class="{ 'hide-ui': controlsHidden }" @wheel.prevent="onWheel">
        <div v-if="active && hasVideo" class="video-ambient" aria-hidden="true">
          <img :src="active.cover" alt="" />
        </div>
        <video ref="videoEl" playsinline @loadeddata="onLoadedData" @error="onVideoError" @timeupdate="onTimeUpdate" @ended="onEnded" @click="togglePlay" @dblclick.stop="toggleLike" @play="playing = true" @pause="playing = false"></video>
        <div v-if="active && !hasVideo" class="poster" :style="{ background: active.colorHex || '#2b1b3d' }">
          <img class="poster-bg" :src="active.cover" alt="" />
          <img class="poster-main" :src="active.cover" :alt="active.title" />
        </div>

        <div v-if="danmakuOn && playing" class="danmaku-layer" aria-hidden="true">
          <span class="dm dm1">前方高能！</span>
          <span class="dm dm2">这一集作画太好了</span>
          <span class="dm dm3">打卡～</span>
          <span class="dm dm4">二次元の魂</span>
        </div>

        <div v-if="heartBurst" class="heart-burst" aria-hidden="true">
          <svg viewBox="0 0 24 24"><path d="M12 21s-8-5.2-8-11a4.5 4.5 0 018-2.8A4.5 4.5 0 0120 10c0 5.8-8 11-8 11z"/></svg>
        </div>

        <div class="top-fade">
          <span class="stage-chip">{{ active?.title || '选择一部剧开始' }}</span>
          <span class="stage-chip soft" v-if="currentVideo">第 {{ currentEp + 1 }} / {{ active?.episodeCount }} 集</span>
        </div>

        <div class="side-actions">
          <button class="act" :class="{ liked: isLiked(currentVideo?.vid || '') }" @click.stop="toggleLike" title="点赞 (双击画面)">
            <svg class="ico" viewBox="0 0 24 24"><path d="M12 21s-8-5.2-8-11a4.5 4.5 0 018-2.8A4.5 4.5 0 0120 10c0 5.8-8 11-8 11z"/></svg>
            <small>{{ isLiked(currentVideo?.vid || '') ? '已赞' : '点赞' }}</small>
          </button>
          <button class="act" :class="{ fav: isFav(active?.seriesId || '') }" @click.stop="toggleFav" title="收藏">
            <svg class="ico" viewBox="0 0 24 24"><path d="M12 2l2.4 6.6L21 11l-6.6 2.4L12 20l-2.4-6.6L3 11l6.6-2.4z"/></svg>
            <small>收藏</small>
          </button>
          <button class="act" @click.stop="shareSeries" title="分享">
            <svg class="ico" viewBox="0 0 24 24"><path d="M4 12v7h16v-7M12 3v12M7 8l5-5 5 5"/></svg>
            <small>分享</small>
          </button>
          <button class="act" @click.stop="drawer = 'episodes'" title="选集">
            <svg class="ico" viewBox="0 0 24 24"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>
            <small>选集</small>
          </button>
          <button class="act" @click.stop="miniMode" title="小窗置顶 (M)">
            <svg class="ico" viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="14" rx="2"/><rect x="11" y="11" width="8" height="6" rx="1"/></svg>
            <small>小窗</small>
          </button>
          <button class="act" @click.stop="fullscreen" title="全屏 (F)">
            <svg class="ico" viewBox="0 0 24 24"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/></svg>
            <small>全屏</small>
          </button>
        </div>

        <div class="bottom-fade">
          <div class="info-row">
            <div class="info-title">{{ active?.title || '等待加载' }}</div>
            <div class="info-sub">{{ active?.intro?.slice(0, 46) || status }}</div>
            <div class="badges">
              <span class="badge">漫剧</span>
              <span class="badge lavender">{{ fmtCount(active?.playCount || 0) }} 播放</span>
              <span class="badge mint">{{ active?.episodeCount || 0 }} 集</span>
            </div>
          </div>
          <div class="progress-row">
            <span>{{ fmt(currentTime) }}</span>
            <input class="seek" type="range" min="0" :max="duration || 100" :value="currentTime" @input="seek(Number(($event.target as HTMLInputElement).value))" />
            <span>{{ fmt(duration) }}</span>
          </div>
          <div class="control-row">
            <button class="round-play" @click="togglePlay">
              <svg v-if="!playing" class="ico" viewBox="0 0 24 24"><path d="M8 5l11 7-11 7z"/></svg>
              <svg v-else class="ico" viewBox="0 0 24 24"><rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/></svg>
            </button>
            <button class="chip-btn" @click="playEpisode(currentEp + 1)" :disabled="!active || currentEp + 1 >= active.episodes.length">下一集</button>
            <select class="chip-select" :value="speed" @change="setSpeed(Number(($event.target as HTMLSelectElement).value))">
              <option :value="0.75">0.75x</option><option :value="1">1.0x</option>
              <option :value="1.25">1.25x</option><option :value="1.5">1.5x</option><option :value="2">2.0x</option>
            </select>
            <select class="chip-select" :value="quality" @change="setQuality(($event.target as HTMLSelectElement).value)">
              <option value="1080p">1080P</option><option value="720p">720P</option><option value="480p">480P</option>
            </select>
            <button class="chip-btn" :class="{ on: danmakuOn }" @click="setDanmaku(!danmakuOn)">弹幕</button>
            <input class="vol" type="range" min="0" max="100" :value="volume" @input="setVolume(Number(($event.target as HTMLInputElement).value))" title="音量" />
          </div>
        </div>
      </div>
    </section>

    <section v-else-if="view === 'discover' || view === 'rank'" class="cards-view">
      <div class="section-head">
        <h2>{{ view === 'rank' ? '人气榜单' : '发现好剧' }}</h2>
        <button class="chip-btn" @click="loadDiscover" :disabled="loading">{{ loading ? '加载中…' : '刷新' }}</button>
      </div>
      <div class="poster-grid">
        <div v-for="(d, i) in (view === 'rank' ? ranked : filtered)" :key="d.seriesId" class="poster-card" @click="selectDrama(d)">
          <div class="poster-img" :style="{ background: d.colorHex || '#3a2449' }">
            <img :src="d.cover" :alt="d.title" loading="lazy" />
            <span class="corner-badge">{{ view === 'rank' ? 'TOP ' + (i + 1) : '漫剧' }}</span>
          </div>
          <div class="poster-title">{{ d.title }}</div>
          <div class="poster-meta">共 {{ d.episodeCount }} 集 · {{ fmtCount(d.playCount) }} 播放</div>
        </div>
      </div>
      <div v-if="!filtered.length && keyword" class="empty">没有找到相关剧集</div>
    </section>

    <section v-else-if="view === 'history'" class="list-view">
      <div class="section-head"><h2>观看历史</h2><button class="chip-btn" @click="loadHistory">刷新</button></div>
      <div v-for="h in history" :key="h.seriesId + h.videoId" class="hist-card" @click="loadDiscover(); view = 'player'">
        <img :src="h.cover" :alt="h.title" loading="lazy" />
        <div class="hist-meta">
          <div class="hist-title">{{ h.title || h.seriesId }}</div>
          <div class="hist-sub">已看 {{ fmt(h.position) }} / {{ fmt(h.duration) }}</div>
          <div class="mini-bar"><i :style="{ width: (h.duration ? Math.min(100, h.position / h.duration * 100) : 0) + '%' }"></i></div>
        </div>
      </div>
      <div v-if="!history.length" class="empty">还没有观看记录，去发现页挑一部吧</div>
    </section>

    <section v-else class="list-view">
      <div class="section-head"><h2>设置与诊断</h2></div>
      <div class="setting-card">
        <div class="setting-block">
          <div class="setting-caption">播放接口 <span class="state-dot" :class="{ ok: upstreamOk }"></span>{{ upstreamOk ? '上游桥接在线' : '上游桥接离线' }}</div>
          <div class="seg">
            <button :class="{ on: playEngine === 'custom' }" @click="switchEngine('custom')">自研播放接口</button>
            <button :class="{ on: playEngine === 'upstream' }" @click="switchEngine('upstream')">原生接口（上游）</button>
          </div>
          <div class="setting-hint">自研：预加载 2 MiB + Range 前缀缓存 + 断点续传；原生：直连上游 /media/{vid}/{quality} 明文 MP4</div>
        </div>
        <div class="setting-block">
          <div class="setting-caption">播放器形态</div>
          <div class="seg">
            <button :class="{ on: layout === 'portrait' }" @click="switchLayout('portrait')">竖屏刷剧</button>
            <button :class="{ on: layout === 'landscape' }" @click="switchLayout('landscape')">沉浸式横屏</button>
          </div>
        </div>
        <label>自动连播下一集 <input type="checkbox" :checked="autoNext" @change="setAutoNext(($event.target as HTMLInputElement).checked)" /></label>
        <label>弹幕显示 <input type="checkbox" :checked="danmakuOn" @change="setDanmaku(($event.target as HTMLInputElement).checked)" /></label>
        <label>音量 <input type="range" min="0" max="100" :value="volume" @input="setVolume(Number(($event.target as HTMLInputElement).value))" /></label>
        <label>上游桥接 CDP <input v-model="settings!.upstreamCdp" placeholder="127.0.0.1:9222" @change="B().UpdateSettings({ upstreamCdp: settings!.upstreamCdp })" /></label>
        <label>预加载大小 (MB) <input type="number" min="0" max="16" :value="Math.round((settings?.prefetchSize || 2097152) / 1048576)" @change="B().UpdateSettings({ prefetchSize: Number(($event.target as HTMLInputElement).value) * 1048576 })" /></label>
        <label>代理地址 <input v-model="settings!.proxyUrl" placeholder="127.0.0.1:7890" @change="B().UpdateSettings({ proxyUrl: settings!.proxyUrl })" /></label>
        <div class="setting-block">
          <div class="setting-caption">自有更新源 · 当前版本 v{{ info?.version || '1.0.1' }}</div>
          <div class="seg">
            <button @click="checkUpdate">检查更新</button>
          </div>
          <div v-if="updateInfo" class="setting-hint">
            <template v-if="updateInfo.error">更新检查失败：{{ updateInfo.error }}</template>
            <template v-else-if="updateInfo.hasUpdate">
              新版本 v{{ updateInfo.latestVersion }} ·
              <a :href="updateInfo.downloadUrl || updateInfo.releaseUrl" target="_blank">下载安装包</a>
            </template>
            <template v-else>已是最新版本 v{{ updateInfo.latestVersion }}</template>
          </div>
        </div>
        <div class="shortcut-note">快捷键：空格 播放/暂停 · ↑↓ 切集 · ←→ 快退/快进 · F 全屏 · M 小窗 · R 横竖屏 · D 弹幕</div>
      </div>
      <pre class="diag">{{ JSON.stringify(info, null, 2) }}</pre>
    </section>

    <div v-if="drawer" class="drawer-mask" @click="drawer = ''">
      <div class="drawer-panel" @click.stop>
        <div class="drawer-head">
          <h3>{{ drawer === 'episodes' ? '选集 · ' + (active?.title || '') : '签名源直连播放' }}</h3>
          <button class="chip-btn" @click="drawer = ''">关闭</button>
        </div>
        <div v-if="drawer === 'episodes'" class="ep-grid">
          <button v-for="(ep, i) in (active?.episodes || []).slice(0, 120)" :key="ep.vid"
                  :class="{ on: i === currentEp }" @click="drawer = ''; playEpisode(i)">{{ i + 1 }}</button>
        </div>
        <div v-else class="source-box">
          <input v-model="sourceInput" placeholder="粘贴已签名视频源 URL，经 127.0.0.1 代理播放" />
          <button class="chip-btn" @click="playCustomSource">代理播放</button>
        </div>
      </div>
    </div>
    <button v-if="view === 'player'" class="source-fab" @click="drawer = drawer === 'source' ? '' : 'source'" title="签名源直连">源</button>
  </div>
</template>
