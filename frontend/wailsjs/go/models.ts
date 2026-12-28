export namespace adopt {
	
	export interface Counts {
	    posts: number;
	    links: number;
	    websites: number;
	}

}

export namespace assistant {
	
	export interface Profile {
	    name: string;
	    dir: string;
	}
	export interface Tool {
	    id: 'claude' | 'cursor' | 'antigravity';
	    name: string;
	    state: 'missing' | 'signed_out' | 'ready' | 'unknown';
	    account: string;
	    plan: string;
	    page: string;
	    command: string;
	    switched: boolean;
	    profiles: Profile[];
	    profile: string;
	}
	export interface Overview {
	    tools: Tool[];
	    last: string;
	}
	export interface Turn {
	    mine: boolean;
	    text: string;
	}
	export interface Change {
	    old: string;
	    new: string;
	}
	export interface Answer {
	    reply: string;
	    body: string;
	    changes: Change[];
	    title: string;
	    tags: string[];
	    missed: number;
	}
	export interface Writing {
	    reply: string;
	    body: string;
	}

}

export namespace bridge {
	
	export interface Message {
	    text: string;
	    selected: string;
	    earlier: assistant.Turn[];
	    words: number;
	    title: string;
	    body: string;
	    link: string;
	    linkText: string;
	    tags: string[];
	}
	
	export interface Info {
	    version: string;
	    dataDir: string;
	}

}

export namespace directory {
	
	export interface Account {
	    id: string;
	    directoryId: string;
	    login: string;
	    email: string;
	    note: string;
	    passwordSet: boolean;
	    joined: boolean;
	    createdAt: string;
	    updatedAt: string;
	}
	export interface AccountInput {
	    id: string;
	    directoryId: string;
	    login: string;
	    email: string;
	    note: string;
	    password: string;
	}
	export interface Directory {
	    id: string;
	    name: string;
	    url: string;
	    home: string;
	    kind: 'directory' | 'launch' | 'blog' | 'community' | 'forum' | 'qa';
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    format: 'plain' | 'markdown' | 'html';
	    maxLength: number;
	    rules: string;
	    topics: string[];
	    priority: number;
	    publisher: string;
	    unverified: boolean;
	    note: string;
	    own: boolean;
	    source: string;
	    checked: string;
	    reached: string;
	}
	export interface Mark {
	    state: 'to_do' | 'sent' | 'approved' | 'rejected';
	    day: string;
	}
	export interface Entry {
	    id: string;
	    name: string;
	    url: string;
	    home: string;
	    kind: 'directory' | 'launch' | 'blog' | 'community' | 'forum' | 'qa';
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    format: 'plain' | 'markdown' | 'html';
	    maxLength: number;
	    rules: string;
	    topics: string[];
	    priority: number;
	    publisher: string;
	    unverified: boolean;
	    note: string;
	    own: boolean;
	    source: string;
	    checked: string;
	    reached: string;
	    mark: Mark;
	    accounts: number;
	    joined: number;
	}
	export interface SkippedLine {
	    line: number;
	    problem: fault.View;
	}
	export interface Imported {
	    added: number;
	    known: number;
	    skipped: SkippedLine[];
	}
	export interface Input {
	    id: string;
	    name: string;
	    url: string;
	    kind: 'directory' | 'launch' | 'blog' | 'community' | 'forum' | 'qa' | '';
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    note: string;
	}
	
	export interface Profile {
	    short: string;
	    long: string;
	    category: string;
	    email: string;
	    phone: string;
	    address: string;
	    logoPath: string;
	    contact: string;
	}

}

export namespace fault {
	
	export interface View {
	    code: string;
	    args: any[];
	}

}

export namespace link {
	
	export interface Added {
	    added: number;
	    known: number;
	}
	export interface Link {
	    id: string;
	    siteId: string;
	    source: string;
	    target: string;
	    note: string;
	    anchor: string;
	    state: 'waiting' | 'dofollow' | 'nofollow' | 'lost';
	    misses: number;
	    problem: string;
	    checkedAt?: string | null;
	    lostAt?: string | null;
	    createdAt: string;
	}
	export interface NewLink {
	    source: string;
	    target: string;
	    note: string;
	}

}

export namespace post {
	
	export interface Copy {
	    websiteId: string;
	    title: string;
	    text: string;
	    html: string;
	    link: string;
	    tags: string;
	}
	export interface VersionInput {
	    websiteId: string;
	    intro: string;
	}
	export interface Input {
	    id: string;
	    title: string;
	    body: string;
	    link: string;
	    linkText: string;
	    tags: string[];
	    versions: VersionInput[];
	}
	export interface Version {
	    websiteId: string;
	    intro: string;
	    state: 'open' | 'unsure' | 'sent' | 'placed';
	    remoteUrl: string;
	    sentAs: string;
	    sentAt?: string | null;
	}
	export interface Post {
	    id: string;
	    siteId: string;
	    title: string;
	    body: string;
	    link: string;
	    linkText: string;
	    tags: string[];
	    versions: Version[];
	    createdAt: string;
	    updatedAt: string;
	}
	export interface Twin {
	    websiteA: string;
	    websiteB: string;
	    percent: number;
	}
	export interface Prepared {
	    copies: Copy[];
	    twins: Twin[];
	}
	export interface Review {
	    token: string;
	    websiteName: string;
	    account: string;
	    submission: wordpress.Submission;
	    before: Version;
	    twins: Twin[];
	}
	
	

}

export namespace publish {
	
	export interface Target {
	    id: string;
	    name: string;
	    slug: string;
	}
	export interface Account {
	    id: string;
	    kind: string;
	    host: string;
	    name: string;
	    targets: Target[];
	    createdAt: string;
	}
	export interface Credentials {
	    username: string;
	    secret: string;
	    appKey: string;
	    appSecret: string;
	}
	export interface Spec {
	    kind: string;
	    name: string;
	    sign: 'key' | 'password' | 'app_password' | 'browser' | 'create' | 'app' | 'none';
	    help: string;
	    title: boolean;
	    minTitle: number;
	    maxTitle: number;
	    tags: number;
	    needTags: boolean;
	    choice: '' | 'category' | 'blog' | 'community';
	    needChoice: boolean;
	    limit: number;
	    anonymous: boolean;
	    expires: number;
	}
	export interface Place {
	    spec: Spec;
	    host: string;
	    help: string;
	    account?: Account;
	    target: string;
	}
	export interface Publication {
	    siteId: string;
	    directoryId: string;
	    postId: string;
	    postTitle: string;
	    state: 'unsure' | 'sent';
	    account: string;
	    target: string;
	    url: string;
	    note: string;
	    expires: string;
	    waiting: boolean;
	    sentAt: string;
	}
	export interface Submission {
	    kind: string;
	    endpoint: string;
	    accountId: string;
	    account: string;
	    target: Target;
	    title: string;
	    body: string;
	    format: 'plain' | 'markdown' | 'html';
	    language: string;
	    tags: string[];
	}
	export interface Review {
	    token: string;
	    place: string;
	    submission: Submission;
	    characters: number;
	    limit: number;
	    before?: Publication;
	}
	
	

}

export namespace register {
	
	export interface Result {
	    browser: string;
	    account: directory.Account;
	    created: boolean;
	}
	export interface Words {
	    filled: string;
	    missing: string;
	    check: string;
	    find: string;
	    none: string;
	    other: string;
	    sending: string;
	    stop: string;
	    stopped: string;
	    wait: string;
	    captcha: string;
	    hand: string;
	    refused: string;
	    done: string;
	}

}

export namespace seoaio {
	
	export interface About {
	    short: string;
	    long: string;
	    category: string;
	}
	export interface Account {
	    signedIn: boolean;
	    server: string;
	    allowLocal: boolean;
	    workspaceId: string;
	    workspaceName: string;
	    device: string;
	    signedInAt?: string | null;
	}
	export interface Line {
	    source: string;
	    target: string;
	    note: string;
	}
	export interface Group {
	    siteId: string;
	    siteName: string;
	    domain: string;
	    links: Line[];
	}
	export interface Batch {
	    server: string;
	    workspaceId: string;
	    groups: Group[];
	}
	export interface Draft {
	    siteId: string;
	    directoryId: string;
	    postId: string;
	    postTitle: string;
	    taskId: string;
	    state: 'writing' | 'done' | 'failed';
	    title: string;
	    body: string;
	    format: 'plain' | 'markdown' | 'html';
	    characters: number;
	    maxLength: number;
	    credits: number;
	    tool: '' | 'claude' | 'cursor' | 'antigravity';
	    problem: string;
	    updatedAt: string;
	}
	export interface Price {
	    expected: number;
	    hold: number;
	}
	export interface Material {
	    title: string;
	    body: string;
	    link: string;
	    linkText: string;
	    tags: string[];
	}
	export interface Place {
	    name: string;
	    url: string;
	    kind: string;
	    format: string;
	    language: string;
	    rules: string;
	    topics: string[];
	    maxLength: number;
	}
	export interface Order {
	    server: string;
	    workspaceId: string;
	    siteId: string;
	    directoryId: string;
	    postId: string;
	    place: Place;
	    post?: Material;
	    about?: About;
	    instruction: string;
	}
	export interface DraftReview {
	    token: string;
	    order: Order;
	    price: Price;
	}
	
	
	
	
	export interface Plan {
	    code: string;
	    name: string;
	    paid: boolean;
	}
	export interface Site {
	    id: string;
	    name: string;
	    domain: string;
	    url: string;
	}
	export interface Overview {
	    account: Account;
	    sites: Site[];
	    site?: Site | null;
	    credits?: number | null;
	    plan: Plan;
	    problem: string;
	    earlier: adopt.Counts;
	}
	
	
	
	export interface Review {
	    token: string;
	    workspace: string;
	    batch: Batch;
	    skipped: number;
	}
	export interface Sent {
	    added: number;
	    known: number;
	}
	export interface SignedOut {
	    everywhere: boolean;
	}

}

export namespace settings {
	
	export interface Settings {
	    language: 'vi' | 'en';
	    theme: 'system' | 'light' | 'dark';
	    autoSend: boolean;
	}

}

export namespace update {
	
	export interface Release {
	    current: string;
	    latest: string;
	    newer: boolean;
	    required: boolean;
	    page: string;
	    download: string;
	    notes: string;
	    published: string;
	    installable: boolean;
	}

}

export namespace website {
	
	export interface Account {
	    name: string;
	    canPublish: boolean;
	}
	export interface Input {
	    id: string;
	    name: string;
	    url: string;
	    kind: 'wordpress' | 'other';
	    username: string;
	    password: string;
	    postUrl: string;
	    allowLocal: boolean;
	}
	export interface Website {
	    id: string;
	    name: string;
	    url: string;
	    kind: 'wordpress' | 'other';
	    username: string;
	    passwordSet: boolean;
	    postUrl: string;
	    allowLocal: boolean;
	    createdAt: string;
	}

}

export namespace wordpress {
	
	export interface Tag {
	    id: number;
	    name: string;
	    new: boolean;
	}
	export interface Submission {
	    postUrl: string;
	    tagUrl: string;
	    username: string;
	    title: string;
	    html: string;
	    status: 'draft' | 'publish';
	    tags: Tag[];
	}

}

