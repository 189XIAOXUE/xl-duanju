export namespace api {
	
	export class Episode {
	    vid: string;
	    title: string;
	    cover: string;
	    duration: number;
	    index: number;
	    vidIndex: number;
	
	    static createFrom(source: any = {}) {
	        return new Episode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vid = source["vid"];
	        this.title = source["title"];
	        this.cover = source["cover"];
	        this.duration = source["duration"];
	        this.index = source["index"];
	        this.vidIndex = source["vidIndex"];
	    }
	}
	export class Drama {
	    seriesId: string;
	    title: string;
	    intro: string;
	    cover: string;
	    colorHex: string;
	    episodeCount: number;
	    playCount: number;
	    firstVid: string;
	    episodes: Episode[];
	    videoId: string;
	    duration: number;
	    videoCover: string;
	
	    static createFrom(source: any = {}) {
	        return new Drama(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seriesId = source["seriesId"];
	        this.title = source["title"];
	        this.intro = source["intro"];
	        this.cover = source["cover"];
	        this.colorHex = source["colorHex"];
	        this.episodeCount = source["episodeCount"];
	        this.playCount = source["playCount"];
	        this.firstVid = source["firstVid"];
	        this.episodes = this.convertValues(source["episodes"], Episode);
	        this.videoId = source["videoId"];
	        this.duration = source["duration"];
	        this.videoCover = source["videoCover"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class HistoryItem {
	    bookId: string;
	    bookName: string;
	    cover: string;
	    readAt: number;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bookId = source["bookId"];
	        this.bookName = source["bookName"];
	        this.cover = source["cover"];
	        this.readAt = source["readAt"];
	    }
	}
	export class Tab {
	    tabType: number;
	    title: string;
	    cellId: string;
	
	    static createFrom(source: any = {}) {
	        return new Tab(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tabType = source["tabType"];
	        this.title = source["title"];
	        this.cellId = source["cellId"];
	    }
	}

}

export namespace config {
	
	export class Settings {
	    dataDir: string;
	    updateSource: string;
	    repo: string;
	    quality: string;
	    speed: number;
	    volume: number;
	    theme: string;
	    proxyUrl: string;
	    autoNext: boolean;
	    prefetch: boolean;
	    danmaku: boolean;
	    miniMode: boolean;
	    alwaysOnTop: boolean;
	    playEngine: string;
	    layout: string;
	    upstreamCdp: string;
	    prefetchSize: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataDir = source["dataDir"];
	        this.updateSource = source["updateSource"];
	        this.repo = source["repo"];
	        this.quality = source["quality"];
	        this.speed = source["speed"];
	        this.volume = source["volume"];
	        this.theme = source["theme"];
	        this.proxyUrl = source["proxyUrl"];
	        this.autoNext = source["autoNext"];
	        this.prefetch = source["prefetch"];
	        this.danmaku = source["danmaku"];
	        this.miniMode = source["miniMode"];
	        this.alwaysOnTop = source["alwaysOnTop"];
	        this.playEngine = source["playEngine"];
	        this.layout = source["layout"];
	        this.upstreamCdp = source["upstreamCdp"];
	        this.prefetchSize = source["prefetchSize"];
	    }
	}

}

export namespace storage {
	
	export class HistoryRecord {
	    seriesId: string;
	    videoId: string;
	    title: string;
	    cover: string;
	    position: number;
	    duration: number;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new HistoryRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seriesId = source["seriesId"];
	        this.videoId = source["videoId"];
	        this.title = source["title"];
	        this.cover = source["cover"];
	        this.position = source["position"];
	        this.duration = source["duration"];
	        this.updatedAt = source["updatedAt"];
	    }
	}

}

