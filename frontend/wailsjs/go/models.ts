export namespace main {
	
	export class UsageLine {
	    type: string;
	    label: string;
	    value?: string;
	    used?: number;
	    limit?: number;
	    unit?: string;
	    resetAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new UsageLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.label = source["label"];
	        this.value = source["value"];
	        this.used = source["used"];
	        this.limit = source["limit"];
	        this.unit = source["unit"];
	        this.resetAt = source["resetAt"];
	    }
	}
	export class ProviderStatus {
	    id: string;
	    name: string;
	    plan?: string;
	    icon: string;
	    color: string;
	    lines: UsageLine[];
	    // Go type: time
	    fetchedAt: any;
	    error?: string;
	    loading: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProviderStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.plan = source["plan"];
	        this.icon = source["icon"];
	        this.color = source["color"];
	        this.lines = this.convertValues(source["lines"], UsageLine);
	        this.fetchedAt = this.convertValues(source["fetchedAt"], null);
	        this.error = source["error"];
	        this.loading = source["loading"];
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

