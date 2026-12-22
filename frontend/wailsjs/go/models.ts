export namespace bridge {
	
	export interface Info {
	    version: string;
	    dataDir: string;
	}

}

export namespace directory {
	
	export interface Directory {
	    id: string;
	    name: string;
	    url: string;
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    note: string;
	    own: boolean;
	    checked: string;
	}
	export interface Mark {
	    state: 'to_do' | 'sent' | 'approved' | 'rejected';
	    day: string;
	    note: string;
	}
	export interface Entry {
	    id: string;
	    name: string;
	    url: string;
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    note: string;
	    own: boolean;
	    checked: string;
	    mark: Mark;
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
	    category: string;
	    country: string;
	    language: string;
	    price: 'free' | 'paid' | 'both' | 'unknown';
	    note: string;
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

export namespace seoaio {
	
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
	}

}

export namespace talk {
	
	export interface Input {
	    id: string;
	    url: string;
	    title: string;
	    keyword: string;
	    state: 'to_answer' | 'answered' | 'skipped';
	    reply: string;
	}
	export interface Query {
	    keyword: string;
	    language: string;
	    exact: boolean;
	    within: string;
	    without: string;
	}
	export interface Search {
	    name: string;
	    place: string;
	    query: string;
	    url: string;
	}
	export interface Thread {
	    id: string;
	    url: string;
	    title: string;
	    keyword: string;
	    state: 'to_answer' | 'answered' | 'skipped';
	    reply: string;
	    createdAt: string;
	    updatedAt: string;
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
	export interface Profile {
	    short: string;
	    long: string;
	    category: string;
	    email: string;
	    phone: string;
	    address: string;
	    logoPath: string;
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
	    profile: Profile;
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

