export namespace avalanche {
	
	export class BatchParams {
	    algorithmId: string;
	    inputLen: number;
	    trials: number;
	    seed: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.algorithmId = source["algorithmId"];
	        this.inputLen = source["inputLen"];
	        this.trials = source["trials"];
	        this.seed = source["seed"];
	        this.mode = source["mode"];
	    }
	}
	export class Single {
	    algorithmId: string;
	    digestBits: number;
	    inputAHex: string;
	    inputBHex: string;
	    lenA: number;
	    lenB: number;
	    inputDistance: number;
	    digestA: string;
	    digestB: string;
	    xor: string;
	    distance: number;
	    percent: number;
	    singleBitTrial: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Single(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.algorithmId = source["algorithmId"];
	        this.digestBits = source["digestBits"];
	        this.inputAHex = source["inputAHex"];
	        this.inputBHex = source["inputBHex"];
	        this.lenA = source["lenA"];
	        this.lenB = source["lenB"];
	        this.inputDistance = source["inputDistance"];
	        this.digestA = source["digestA"];
	        this.digestB = source["digestB"];
	        this.xor = source["xor"];
	        this.distance = source["distance"];
	        this.percent = source["percent"];
	        this.singleBitTrial = source["singleBitTrial"];
	    }
	}

}

export namespace dto {
	
	export class Algorithm {
	    id: string;
	    name: string;
	    digestBits: number;
	    digestBytes: number;
	    family: string;
	    legacy: boolean;
	    note: string;
	    library: string;
	
	    static createFrom(source: any = {}) {
	        return new Algorithm(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.digestBits = source["digestBits"];
	        this.digestBytes = source["digestBytes"];
	        this.family = source["family"];
	        this.legacy = source["legacy"];
	        this.note = source["note"];
	        this.library = source["library"];
	    }
	}
	export class CompareResult {
	    ok: boolean;
	    match: boolean;
	    error: string;
	    expectedHex: string;
	    actualHex: string;
	    expectedFormat: string;
	    bytes: string;
	
	    static createFrom(source: any = {}) {
	        return new CompareResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.match = source["match"];
	        this.error = source["error"];
	        this.expectedHex = source["expectedHex"];
	        this.actualHex = source["actualHex"];
	        this.expectedFormat = source["expectedFormat"];
	        this.bytes = source["bytes"];
	    }
	}
	export class Digest {
	    algorithmId: string;
	    name: string;
	    bits: number;
	    hex: string;
	    base64: string;
	
	    static createFrom(source: any = {}) {
	        return new Digest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.algorithmId = source["algorithmId"];
	        this.name = source["name"];
	        this.bits = source["bits"];
	        this.hex = source["hex"];
	        this.base64 = source["base64"];
	    }
	}
	export class FileJobRequest {
	    paths: string[];
	    algorithms: string[];
	    workers: number;
	
	    static createFrom(source: any = {}) {
	        return new FileJobRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.algorithms = source["algorithms"];
	        this.workers = source["workers"];
	    }
	}
	export class FolderGenerateRequest {
	    scanJobId: string;
	    overwriteApproved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FolderGenerateRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scanJobId = source["scanJobId"];
	        this.overwriteApproved = source["overwriteApproved"];
	    }
	}
	export class FolderScanRequest {
	    root: string;
	    recursive: boolean;
	    includeGlobs: string[];
	    excludeGlobs: string[];
	    includeExtensions: string[];
	    excludeExtensions: string[];
	    excludeHidden: boolean;
	    excludeSystem: boolean;
	    includeChecksumFiles: boolean;
	    algorithms: string[];
	    outputMode: string;
	    destDir: string;
	    workers: number;
	
	    static createFrom(source: any = {}) {
	        return new FolderScanRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.recursive = source["recursive"];
	        this.includeGlobs = source["includeGlobs"];
	        this.excludeGlobs = source["excludeGlobs"];
	        this.includeExtensions = source["includeExtensions"];
	        this.excludeExtensions = source["excludeExtensions"];
	        this.excludeHidden = source["excludeHidden"];
	        this.excludeSystem = source["excludeSystem"];
	        this.includeChecksumFiles = source["includeChecksumFiles"];
	        this.algorithms = source["algorithms"];
	        this.outputMode = source["outputMode"];
	        this.destDir = source["destDir"];
	        this.workers = source["workers"];
	    }
	}
	export class JobRef {
	    jobId: string;
	
	    static createFrom(source: any = {}) {
	        return new JobRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	    }
	}
	export class ManifestInfo {
	    path: string;
	    name: string;
	    dir: string;
	    size: string;
	    detected: Algorithm[];
	    candidates: Algorithm[];
	    firstDigestHexLen: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ManifestInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.detected = this.convertValues(source["detected"], Algorithm);
	        this.candidates = this.convertValues(source["candidates"], Algorithm);
	        this.firstDigestHexLen = source["firstDigestHexLen"];
	        this.error = source["error"];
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
	export class ManifestSpec {
	    path: string;
	    algorithm: string;
	
	    static createFrom(source: any = {}) {
	        return new ManifestSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.algorithm = source["algorithm"];
	    }
	}
	export class PlannedOutput {
	    path: string;
	    kind: string;
	    exists: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new PlannedOutput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.exists = source["exists"];
	        this.error = source["error"];
	    }
	}
	export class PublishReport {
	    published: boolean;
	    partial: boolean;
	    reason: string;
	    committed: string[];
	    failed: string[];
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new PublishReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.published = source["published"];
	        this.partial = source["partial"];
	        this.reason = source["reason"];
	        this.committed = source["committed"];
	        this.failed = source["failed"];
	        this.count = source["count"];
	    }
	}
	export class ResultsPage {
	    jobId: string;
	    offset: number;
	    total: number;
	    rows: any[];
	
	    static createFrom(source: any = {}) {
	        return new ResultsPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	        this.offset = source["offset"];
	        this.total = source["total"];
	        this.rows = source["rows"];
	    }
	}
	export class SidecarPlan {
	    outputs: PlannedOutput[];
	    conflicts: number;
	    skipped: number;
	
	    static createFrom(source: any = {}) {
	        return new SidecarPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputs = this.convertValues(source["outputs"], PlannedOutput);
	        this.conflicts = source["conflicts"];
	        this.skipped = source["skipped"];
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
	export class TextHashRequest {
	    requestId: number;
	    input: string;
	    format: string;
	    lineEnding: string;
	    algorithms: string[];
	
	    static createFrom(source: any = {}) {
	        return new TextHashRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.input = source["input"];
	        this.format = source["format"];
	        this.lineEnding = source["lineEnding"];
	        this.algorithms = source["algorithms"];
	    }
	}
	export class TextHashResult {
	    requestId: number;
	    ok: boolean;
	    error: string;
	    tooLarge: boolean;
	    bytes: string;
	    bits: string;
	    codePoints: number;
	    lines: number;
	    encoding: string;
	    digests: Digest[];
	    elapsedUs: number;
	
	    static createFrom(source: any = {}) {
	        return new TextHashResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	        this.tooLarge = source["tooLarge"];
	        this.bytes = source["bytes"];
	        this.bits = source["bits"];
	        this.codePoints = source["codePoints"];
	        this.lines = source["lines"];
	        this.encoding = source["encoding"];
	        this.digests = this.convertValues(source["digests"], Digest);
	        this.elapsedUs = source["elapsedUs"];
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
	export class TextVerifyRequest {
	    input: string;
	    format: string;
	    lineEnding: string;
	    algorithm: string;
	    expected: string;
	
	    static createFrom(source: any = {}) {
	        return new TextVerifyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.input = source["input"];
	        this.format = source["format"];
	        this.lineEnding = source["lineEnding"];
	        this.algorithm = source["algorithm"];
	        this.expected = source["expected"];
	    }
	}
	export class VerifyRequest {
	    mode: string;
	    path: string;
	    algorithm: string;
	    expected: string;
	    manifests: ManifestSpec[];
	    root: string;
	    reportExtra: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VerifyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.path = source["path"];
	        this.algorithm = source["algorithm"];
	        this.expected = source["expected"];
	        this.manifests = this.convertValues(source["manifests"], ManifestSpec);
	        this.root = source["root"];
	        this.reportExtra = source["reportExtra"];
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

}

export namespace jobs {
	
	export class Snapshot {
	    jobId: string;
	    kind: string;
	    label: string;
	    heavy: boolean;
	    seq: number;
	    state: string;
	    phase: string;
	    filesDone: number;
	    filesTotal: number;
	    bytesDone: string;
	    bytesTotal: string;
	    algBytes: string;
	    rateBps: number;
	    etaSeconds: number;
	    elapsedMs: number;
	    current: string;
	    message: string;
	    error: string;
	    counters: Record<string, number>;
	    resultCount: number;
	    startedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.heavy = source["heavy"];
	        this.seq = source["seq"];
	        this.state = source["state"];
	        this.phase = source["phase"];
	        this.filesDone = source["filesDone"];
	        this.filesTotal = source["filesTotal"];
	        this.bytesDone = source["bytesDone"];
	        this.bytesTotal = source["bytesTotal"];
	        this.algBytes = source["algBytes"];
	        this.rateBps = source["rateBps"];
	        this.etaSeconds = source["etaSeconds"];
	        this.elapsedMs = source["elapsedMs"];
	        this.current = source["current"];
	        this.message = source["message"];
	        this.error = source["error"];
	        this.counters = source["counters"];
	        this.resultCount = source["resultCount"];
	        this.startedAt = source["startedAt"];
	    }
	}

}

export namespace main {
	
	export class AppInfo {
	    version: string;
	    dataDir: string;
	    portable: boolean;
	    warnings: string[];
	    goVersion: string;
	    schema: number;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.dataDir = source["dataDir"];
	        this.portable = source["portable"];
	        this.warnings = source["warnings"];
	        this.goVersion = source["goVersion"];
	        this.schema = source["schema"];
	    }
	}
	export class AvalancheSingleRequest {
	    algorithm: string;
	    mode: string;
	    inputA: string;
	    formatA: string;
	    inputB: string;
	    formatB: string;
	    byteIndex: number;
	    bitIndex: number;
	
	    static createFrom(source: any = {}) {
	        return new AvalancheSingleRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.algorithm = source["algorithm"];
	        this.mode = source["mode"];
	        this.inputA = source["inputA"];
	        this.formatA = source["formatA"];
	        this.inputB = source["inputB"];
	        this.formatB = source["formatB"];
	        this.byteIndex = source["byteIndex"];
	        this.bitIndex = source["bitIndex"];
	    }
	}
	export class AvalancheSingleResult {
	    ok: boolean;
	    error: string;
	    result: avalanche.Single;
	
	    static createFrom(source: any = {}) {
	        return new AvalancheSingleResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.error = source["error"];
	        this.result = this.convertValues(source["result"], avalanche.Single);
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
	export class BenchmarkRequest {
	    mode: string;
	    algorithms: string[];
	    blockSize: number;
	    messageSize: number;
	    durationSec: number;
	    repeats: number;
	    fileName: string;
	    combined: boolean;
	    filePath: string;
	
	    static createFrom(source: any = {}) {
	        return new BenchmarkRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.algorithms = source["algorithms"];
	        this.blockSize = source["blockSize"];
	        this.messageSize = source["messageSize"];
	        this.durationSec = source["durationSec"];
	        this.repeats = source["repeats"];
	        this.fileName = source["fileName"];
	        this.combined = source["combined"];
	        this.filePath = source["filePath"];
	    }
	}
	export class ExportRequest {
	    jobId: string;
	    format: string;
	    raw: boolean;
	    onlyFailures: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	        this.format = source["format"];
	        this.raw = source["raw"];
	        this.onlyFailures = source["onlyFailures"];
	    }
	}
	export class SettingsInfo {
	    settings: storage.Settings;
	    defaults: storage.Settings;
	    uiFonts: string[];
	    digestFonts: string[];
	
	    static createFrom(source: any = {}) {
	        return new SettingsInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = this.convertValues(source["settings"], storage.Settings);
	        this.defaults = this.convertValues(source["defaults"], storage.Settings);
	        this.uiFonts = source["uiFonts"];
	        this.digestFonts = source["digestFonts"];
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

}

export namespace storage {
	
	export class Entry {
	    id: string;
	    operation: string;
	    timestamp: string;
	    algorithms: string[];
	    counts: Record<string, number>;
	    durationMs: number;
	    outcome: string;
	    digests?: string[];
	    names?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.operation = source["operation"];
	        this.timestamp = source["timestamp"];
	        this.algorithms = source["algorithms"];
	        this.counts = source["counts"];
	        this.durationMs = source["durationMs"];
	        this.outcome = source["outcome"];
	        this.digests = source["digests"];
	        this.names = source["names"];
	    }
	}
	export class HistorySettings {
	    enabled: boolean;
	    limit: number;
	    storeDigests: boolean;
	    storeBasenames: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HistorySettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.limit = source["limit"];
	        this.storeDigests = source["storeDigests"];
	        this.storeBasenames = source["storeBasenames"];
	    }
	}
	export class Settings {
	    schemaVersion: number;
	    theme: string;
	    uiScale: number;
	    uiFont: string;
	    digestFont: string;
	    hexCase: string;
	    outputFormat: string;
	    defaultAlgorithms: string[];
	    liveHash: boolean;
	    debounceMs: number;
	    workers: number;
	    recursiveDefault: boolean;
	    excludeHidden: boolean;
	    reducedMotion: boolean;
	    history: HistorySettings;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.theme = source["theme"];
	        this.uiScale = source["uiScale"];
	        this.uiFont = source["uiFont"];
	        this.digestFont = source["digestFont"];
	        this.hexCase = source["hexCase"];
	        this.outputFormat = source["outputFormat"];
	        this.defaultAlgorithms = source["defaultAlgorithms"];
	        this.liveHash = source["liveHash"];
	        this.debounceMs = source["debounceMs"];
	        this.workers = source["workers"];
	        this.recursiveDefault = source["recursiveDefault"];
	        this.excludeHidden = source["excludeHidden"];
	        this.reducedMotion = source["reducedMotion"];
	        this.history = this.convertValues(source["history"], HistorySettings);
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

}

