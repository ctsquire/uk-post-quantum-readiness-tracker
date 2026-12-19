# Search and link previews

Use the [release procedure](RELEASES.md) to publish changes. A merge alone leaves the public site on the current release. Check the live HTML after promotion.

## Verify and submit the site

1. In [Google Search Console](https://search.google.com/search-console), select or add the URL-prefix property `https://ctsquire.github.io/uk-post-quantum-readiness-tracker/`. Use the project path including its trailing slash.
2. If verification is required, choose the [HTML tag method](https://support.google.com/webmasters/answer/9008080). Add the exact public verification meta tag provided by the service inside the head of `internal/dashboard/index.html.tmpl`. Include it in a reviewed release and keep the tag there after verification. Never commit credentials, cookies or API keys.
3. Submit [sitemap.xml](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/sitemap.xml) in the Sitemaps report. Verify the same property with [Bing Webmaster Tools](https://www.bing.com/webmasters/) and submit the same sitemap. A project-path robots.txt cannot control crawling of the GitHub Pages host.
4. Use [URL Inspection](https://support.google.com/webmasters/answer/9012289) on the home page, research page, the three assessed sectors and the dated brief. Compare Google's selected canonical with the published URL. Request indexing for newly published pages. A sitemap helps discovery but does not guarantee inclusion.
5. Record indexed pages, non-branded queries, impressions, clicks and referring pages. Compare consecutive 28-day periods and note changes to coverage and publication dates.

## Check a release

- Open the homepage, the website and email research, a sector and an organisation. Check the page title, heading, description and canonical address against the content.
- Use the [Rich Results Test](https://search.google.com/test/rich-results) on the homepage and research page. Each dataset links its own CSV and JSON. Empty builds omit dataset markup.
- Inspect a link in [LinkedIn Post Inspector](https://www.linkedin.com/post-inspector/). The shared 1200 × 630 image uses the dashboard logo and Inter typeface. It deliberately omits counts that can change between visits.
- Measure uncompressed HTML with a full history. [Googlebot reads the first 2 MB](https://developers.google.com/search/docs/crawling-indexing/googlebot). Include the comparison history script in offline copies. Watch for growth as new organisations and scans are added.
- A dated research brief keeps its original figures and cites a specific run and version. The downloadable run may be reassessed in later builds. Check the links to archived evidence. The December brief appears only in builds that include its source run.
