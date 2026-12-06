# NHS trust mail domain review

Checked 6 December 2026 for [issue #34][issue]. The [NHS trust data][data]
has 84 of 199 trusts with a sourced mail domain. The earlier findings are
recorded in [PR #38][pr38], [PR #47][pr47] and [PR #50][pr50].

The follow-up covered all 116 trusts that still had empty lists after #50.
It retrieved 400 public home and linked contact, service, FOI, patient
advice, media or privacy pages. Direct retrieval of the home page failed
for 26 trusts. Earlier source links and targeted searches provided
additional evidence where available. Of 36 candidate domains rechecked
through Google DNS over HTTPS, 35 returned no MX and one returned a target
under the reserved `.invalid` domain.

East of England Community Health and Care publishes an address at
`nchc.nhs.uk` on its [armed forces service page][eec]. The domain is
inherited from [Norfolk Community Health and Care][rename]. DNS returned MX
priority 0 at `nchc-nhs-uk.mail.protection.outlook.com`. Gloucestershire
Health and Care publishes a contact at `ghc.nhs.uk` in a [public FOI
response][ghc]. That page replaces the previous PDF citation. DNS returned
MX priority 5 at `ghc-nhs-uk.mail.protection.outlook.com`.

When a correction comes in or a trust changes website or merges, find its
row by NHS Organisation Data Service (ODS) code. For an empty list, check the
trust's public contact and service pages, including predecessor pages where
the current trust confirms the relationship. For a listed domain, recheck
the cited page if it disappears or the trust announces a mail change.
Confirm candidate routing with an MX lookup such as
`nslookup -type=mx example.nhs.uk`. DNS alone does not establish ownership or
that a published address is still current. Update the cited source and
review outcome together, date the check, and run
`go run ./cmd/pqtracker validate`. Validation rejects the shared
`nhs.net` service for NHS trusts.

The rows record the 115 empty lists at the end of this pass. NHSmail
observations apply only to the reviewed pages. “No MX returned” applies to
the domain checked, which may be the website domain. A failed fetch or a
DNS error leaves the outcome unresolved. The source links are starting
points for a recheck and may include historical evidence.

| ODS | Trust | Outcome | Source pages reviewed |
| --- | --- | --- | --- |
| RCF | Airedale NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.airedale-trust.nhs.uk/contact-us/) |
| RTK | Ashford and St Peter's Hospitals NHS Foundation Trust | No qualifying address confirmed | [1](https://ashfordstpeters.nhs.uk/main-hospital-contacts) |
| RVN | Avon and Wiltshire Mental Health Partnership NHS Trust | NHSmail found on checked pages | [1](https://www.awp.nhs.uk/), [2](https://www.awp.nhs.uk/contact-us) |
| RF4 | Barking, Havering and Redbridge University Hospitals NHS Trust | Published domain returned no MX | [1](https://www.bhrhospitals.nhs.uk/our-patients-as-partners/) |
| RFF | Barnsley Hospital NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.barnsleyhospital.nhs.uk/services/communications-team) |
| R1H | Barts Health NHS Trust | Published domain returned no MX | [1](https://www.bartshealth.nhs.uk/ophthalmology) |
| RYW | Birmingham Community Healthcare NHS Foundation Trust | Published domain returned no MX | [1](https://www.bhamcommunity.nhs.uk/foi-decisions) |
| RQ3 | Birmingham Women's and Children's NHS Foundation Trust | NHSmail found on checked pages | [1](https://bwc.nhs.uk/accessibility-statement) |
| RXL | Blackpool Teaching Hospitals NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.blackpoolteachinghospitals.nhs.uk/contact-us) |
| RXQ | Buckinghamshire Healthcare NHS Trust | Published domain returned no MX | [1](https://www.buckshealthcare.nhs.uk/wp-content/uploads/2021/04/FOI-leaflet-2022.pdf#page=1) |
| RGT | Cambridge University Hospitals NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.cuh.nhs.uk/patient-information/nurse-led-liver-disease-telephone-clinic/), [2](https://www.cuh.nhs.uk/patient-privacy/email-disclaimer/) |
| RV3 | Central and North West London NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.cnwl.nhs.uk/about/freedom-information-foi), [2](https://www.cnwl.nhs.uk/news/milton-keynes-winter-wellbeing-toolkit-supporting-you-stay-healthy-and-prevent-illness) |
| RYX | Central London Community Healthcare NHS Trust | The 2017 media address is superseded by NHSmail on the current contact page. | [1](https://clch.nhs.uk/about-us/news/clch-spring-edition-out-now), [2](https://clch.nhs.uk/about-us/contact-us) |
| RQM | Chelsea and Westminster Hospital NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.chelwest.nhs.uk/your-visit/patient-leaflets/ccgs) |
| RXA | Cheshire and Wirral Partnership NHS Foundation Trust | Only a historical PDF supports the address with MX. | [1](https://webstore.cwp.nhs.uk/publications/5-19healthandwellbeingserviceleaflet.pdf), [2](https://www.cwp.nhs.uk/getting-help/leaflet-library/test-leaflet-library/adult-adhd-service) |
| RFS | Chesterfield Royal Hospital NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.chesterfieldroyal.nhs.uk/patients-visitors-and-carers/advice-and-support/patient-advice-and-liaison-service-pals-text-and-form), [2](https://www.chesterfieldroyal.nhs.uk/about-us/contact-and-find-us/freedom-information-requests) |
| RJ8 | Cornwall Partnership NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.cornwallft.nhs.uk/contact-us), [2](https://www.cornwallft.nhs.uk/pact/) |
| RJR | Countess of Chester Hospital NHS Foundation Trust | Only a historical PDF supports the address with MX. | [1](https://www.coch.nhs.uk/contact-us/.aspx), [2](https://www.coch.nhs.uk/media/71534/statement_of_purpose_cqc_updated_dec_2012.pdf) |
| RXP | County Durham and Darlington NHS Foundation Trust | The only supporting page gives a named contact for an older project. | [1](https://www.cddft.nhs.uk/services/pharmacy-medicine-management) |
| RJ6 | Croydon Health Services NHS Trust | No MX returned for the domain checked | [1](https://www.croydonhealthservices.nhs.uk/contact-us), [2](https://www.croydonhealthservices.nhs.uk/patient-experience-and-pals/) |
| RN7 | Dartford and Gravesham NHS Trust | NHSmail found on checked pages | [1](https://www.dgt.nhs.uk/contact-us) |
| RY8 | Derbyshire Community Health Services NHS Foundation Trust | NHSmail found on checked pages | [1](https://dchs.nhs.uk/contact-and-find-us) |
| RXM | Derbyshire Healthcare NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.derbyshirehealthcareft.nhs.uk/application/files/1615/4955/4450/sharing-information-with-family-and-carers-handbook.pdf), [2](https://www.derbyshirehealthcareft.nhs.uk/contact-us/contacts) |
| RWV | Devon Partnership NHS Trust | NHSmail found on checked pages | [1](https://www.dpt.nhs.uk/get-in-touch) |
| RP5 | Doncaster and Bassetlaw Teaching Hospitals NHS Foundation Trust | The main contact page gives a replacement NHSmail PALS address. | [1](https://www.dbth.nhs.uk/major-gynaecological-surgery/), [2](https://www.dbth.nhs.uk/contact/) |
| RDY | Dorset Healthcare University NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.dorsethealthcare.nhs.uk/patients-and-visitors/patient-experience) |
| RWH | East and North Hertfordshire Teaching NHS Trust | No MX returned for the domain checked | [1](https://www.enherts-tr.nhs.uk/wp-content/uploads/2019/10/Comments-compliments-concerns-complaints-V8.1-06.2025.pdf) |
| RJN | East Cheshire NHS Trust | No MX returned for the domain checked | [1](https://trust.eastcheshire.nhs.uk/corporate-services/customer-care) |
| RVV | East Kent Hospitals University NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.ekhuft.nhs.uk/contact-us/giving-feedback/pals), [2](https://www.ekhuft.nhs.uk/about-us/policies/) |
| RWK | East London NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.elft.nhs.uk/how-contact-us) |
| RXC | East Sussex Healthcare NHS Trust | No MX returned for the domain checked | [1](https://www.esht.nhs.uk/about-us/contact-us/requests-for-copies-of-health-records/), [2](https://www.esht.nhs.uk/wp-content/uploads/2017/08/24th-September-2014-Annual-general-meeting.pdf) |
| R1L | Essex Partnership University NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.eput.nhs.uk/contact/patient-advice-and-liaison-service/), [2](https://www.eput.nhs.uk/wp-content/uploads/2025/05/nept-annual-report-and-accounts-2016-17.pdf) |
| RDU | Frimley Health NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.fhft.nhs.uk/patients-and-visitors/share-your-experience/make-suggestion-or-raise-concern), [2](https://www.fhft.nhs.uk/media/2175/temp_staffing_faqs.pdf) |
| RR7 | Gateshead Health NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.gatesheadhealth.nhs.uk/services/patient-advice-and-liaison-service-pals/) |
| RTE | Gloucestershire Hospitals NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.gloshospitals.nhs.uk/contact-us/feedback-and-complaints-pals/), [2](https://www.gloshospitals.nhs.uk/media/documents/Major_Incident_Response_Plan_V9_Dec_2022_FHdja2c.pdf) |
| RN3 | Great Western Hospitals NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.gwh.nhs.uk/wards-and-departments/p/patient-advice-and-liaison-service-pals/), [2](https://www.gwh.nhs.uk/media/3c2is3dp/gwh-annual-report-2025-26-final.pdf) |
| RCD | Harrogate and District NHS Foundation Trust | The supporting page advertises a 2019 recruitment event. | [1](https://www.hdft.nhs.uk/news/harrogate-nurse-encourages-people-along-to-nhs-recruitment-event/) |
| R1A | Herefordshire and Worcestershire Health and Care NHS Trust | No MX returned for the domain checked | [1](https://www.hacw.nhs.uk/quality-and-safety/single-sex-accommodation-998/) |
| RY4 | Hertfordshire Community NHS Trust | No MX returned for the domain checked | [1](https://www.hct.nhs.uk/work-with-us---current-vacancies/), [2](https://www.hct.nhs.uk/compliments-and-complaints) |
| RWR | Hertfordshire Partnership University NHS Foundation Trust | The indexed page lists NHSmail alongside the old address. The live fetch returned 403. | [1](https://www.hpft.nhs.uk/about-us/trust-governors/) |
| RQX | Homerton Healthcare NHS Foundation Trust | No MX returned for the domain checked | [1](https://cityandhackneytalkingtherapies.homerton.nhs.uk/appointments-policy/), [2](https://www.homerton.nhs.uk/accessibility) |
| RWA | Hull University Teaching Hospitals NHS Trust | No MX returned for the domain checked | [1](https://www.hey.nhs.uk/maternity/antenatal-screening-2/), [2](https://www.nlg.nhs.uk/news/boards-agree-future-direction-for-huth-and-nlag-following-review/) |
| RV9 | Humber Teaching NHS Foundation Trust | Only a historical leaflet supports the address with MX. | [1](https://www.humber.nhs.uk/about/who-we-are-and-what-we-do/), [2](https://eastridingtalkingtherapies.humber.nhs.uk/wp-content/uploads/2014/09/GP.pdf) |
| RYJ | Imperial College Healthcare NHS Trust | Indexed service pages show a candidate with MX. Direct retrieval returned HTTP 403, so the live address could not be confirmed. | [1](https://www.imperial.nhs.uk/our-services/ear-nose-and-throat), [2](https://www.imperial.nhs.uk/our-services/orthopaedics/hand-therapy) |
| R1F | Isle of Wight NHS Trust | NHSmail found on checked pages | [1](https://www.iow.nhs.uk/contact-us/patient-advice-and-liaison-service), [2](https://www.iow.nhs.uk/about-us) |
| RXY | Kent and Medway Mental Health NHS Trust | No MX returned for the domain checked | [1](https://www.kentmedwaymentalhealth.nhs.uk/news-and-events/news/rosewood-mother-and-baby-unit-mbu-sets-date-to-open-for-referrals/), [2](https://www.kentmedwaymentalhealth.nhs.uk/feedback) |
| RYY | Kent Community Health NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.kentcht.nhs.uk/about-us/ensuring-quality/) |
| RNQ | Kettering General Hospital NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.kgh.nhs.uk/council-of-governor-meetings/), [2](https://www.kgh.nhs.uk/about-us) |
| RJZ | King's College Hospital NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.kch.nhs.uk/about/corporate-information/freedom-of-information/) |
| RAX | Kingston and Richmond NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.kingstonandrichmond.nhs.uk/patients-and-families/patient-records-and-privacy/freedom-information-and-access-records), [2](https://www.england.nhs.uk/publication/kingston-hospital-nhs-foundation-trust/) |
| RGD | Leeds and York Partnership NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.leedsandyorkpft.nhs.uk/corporate/freedom-of-information/), [2](https://www.leedsandyorkpft.nhs.uk/advice-support/complaints-and-comments/) |
| RY6 | Leeds Community Healthcare NHS Trust | NHSmail found on checked pages | [1](https://leedscommunityhealthcare.nhs.uk/contact-us/press-and-media-enquiries/), [2](https://leedscommunityhealthcare.nhs.uk/about-us/access-to-information/data-requests-your-privacy/) |
| RR8 | Leeds Teaching Hospitals NHS Trust | No MX returned for the domain checked | [1](https://www.leedsth.nhs.uk/wp-content/uploads/2025/06/LTHT-Quality-Account-2024-25-final.pdf) |
| RJ2 | Lewisham and Greenwich NHS Trust | NHSmail found on checked pages | [1](https://www.lewishamandgreenwich.nhs.uk/contact-us) |
| RY5 | Lincolnshire Community Health Services NHS Trust | NHSmail found on checked pages | [1](https://www.lincolnshirecommunityhealthservices.nhs.uk/contact-us), [2](https://lincolnshirecommunityhealthservices.nhs.uk/latest-news/two-local-nhs-organisations-formally-come-together-group) |
| RRU | London Ambulance Service NHS Trust | Only a historical annual report supports the address with MX. | [1](https://www.londonambulance.nhs.uk/download/26585/?tmstv=1770170809#page=17) |
| R1K | London North West University Healthcare NHS Trust | NHSmail found on checked pages | [1](https://www.lnwh.nhs.uk/accessibility/), [2](https://www.lnwh.nhs.uk/foi) |
| RWF | Maidstone and Tunbridge Wells NHS Trust | No MX returned for the domain checked | [1](https://www.mtw.nhs.uk/media-enquiries-and-press) |
| RPA | Medway NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.medway.nhs.uk/contact-us/comments-about-your-care/) |
| RAJ | Mid and South Essex NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.mse.nhs.uk/pals), [2](https://www.mse.nhs.uk/get-involved) |
| RXF | Mid Yorkshire Teaching NHS Trust | NHSmail found on checked pages | [1](https://www.midyorks.nhs.uk/feedback/), [2](https://www.midyorks.nhs.uk/corporate-publications) |
| RWW | North Cheshire and Mersey NHS Foundation Trust | NHSmail found on checked pages | [1](https://northcheshireandmersey.nhs.uk/about-us/how-we-work/organisation-structure/), [2](https://northcheshireandmersey.nhs.uk/media/fknbgvmz/zncm-publictrust-board-agenda-and-papers-01042026.pdf) |
| G6V2S | North London NHS Foundation Trust | The trust announced migration to NHSmail. Its former `candi.nhs.uk` domain still returned no MX. | [1](https://www.northlondonmentalhealth.nhs.uk/news/change-of-email-address-for-camden-and-islington-nhs-foundation-trust-3616/), [2](https://www.northlondonmentalhealth.nhs.uk/service-details/service/south-islington-recovery-team-137/) |
| RVW | North Tees and Hartlepool NHS Foundation Trust | Only a historical annual report supports the address with MX. | [1](https://www.nth.nhs.uk/contact/), [2](https://www.nth.nhs.uk/wp-content/uploads/2023/02/Annual-report-and-Accounts-2018-19-WEB.pdf#page=50) |
| RGN | North West Anglia NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.nwangliaft.nhs.uk/contact-us) |
| RNS | Northampton General Hospital NHS Trust | No MX returned for the domain checked | [1](https://www.northamptongeneral.nhs.uk/About/Information-and-Data-Protection/Freedom-of-Information-Act/Freedom-of-Information-Act-2000/Publication-Scheme/What-we-spend-and-how-we-spend-it.aspx) |
| RJL | Northern Lincolnshire and Goole NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.nlg.nhs.uk/contact/), [2](https://www.nlg.nhs.uk/about/our-group/about-the-group/) |
| K0N6A | Online NHS Trust | NHSmail found on checked pages | [1](https://onlinetrust.nhs.uk/contact/) |
| RPG | Oxleas NHS Foundation Trust | NHSmail found on checked pages | [1](https://oxleas.nhs.uk/pals), [2](https://oxleas.nhs.uk/patient-safety) |
| RT2 | Pennine Care NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.penninecare.nhs.uk/contact?id=1211), [2](https://www.penninecare.nhs.uk/compliments-and-complaints) |
| RHU | Portsmouth Hospitals University NHS Trust | No MX returned for the domain checked | [1](https://www.porthosp.nhs.uk/accessibility), [2](https://www.porthosp.nhs.uk/departments-and-services/radiotherapy/our-team) |
| RPC | Queen Victoria Hospital NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.qvh.nhs.uk/2019/11/outstanding-staff-recognised-for-changing-the-lives-of-patients/) |
| RXE | Rotherham Doncaster and South Humber NHS Foundation Trust | No qualifying address confirmed | [1](https://www.rdash.nhs.uk/policies/grievance-and-dispute-policy/) |
| REF | Royal Cornwall Hospitals NHS Trust | NHSmail found on checked pages | [1](https://royalcornwallhospitals.nhs.uk/services/emergency-department-ed/), [2](https://royalcornwallhospitals.nhs.uk/organisation/our-publication-scheme/) |
| RH8 | Royal Devon University Healthcare NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.royaldevon.nhs.uk/get-in-touch/), [2](https://www.royaldevon.nhs.uk/patients-visitors/outpatients/changing-your-outpatient-appointment/) |
| RAL | Royal Free London NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.royalfree.nhs.uk/contact-us/contact-media-team), [2](https://www.royalfree.nhs.uk/services/emergency-department-royal-free-hospital) |
| RAN | Royal National Orthopaedic Hospital NHS Trust | The current research contact page gives NHSmail. An indexed version showed the old trust domain. | [1](https://www.rnoh.nhs.uk/research-and-innovation/meet-rd-team) |
| RGM | Royal Papworth Hospital NHS Foundation Trust | The current Wi-Fi policy gives inconsistent helpdesk addresses. | [1](https://royalpapworth.nhs.uk/wifi-aup) |
| RA2 | Royal Surrey NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.royalsurrey.nhs.uk/patient-advice-and-liaison-service), [2](https://www.royalsurrey.nhs.uk/useful-contacts-) |
| RNZ | Salisbury NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.salisbury.nhs.uk/wards-departments/departments/eye-clinic/frequently-asked-questions/) |
| RXK | Sandwell and West Birmingham Hospitals NHS Trust | NHSmail found on checked pages | [1](https://www.swbh.nhs.uk/contact-us/faqs/) |
| RCU | Sheffield Children's NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.sheffieldchildrens.nhs.uk/services/major-trauma/), [2](https://www.sheffieldchildrens.nhs.uk/your-information/) |
| RHQ | Sheffield Teaching Hospitals NHS Foundation Trust | No MX returned for the domain checked | [1](https://arts.sth.nhs.uk/newsarchive.html), [2](https://www.sth.nhs.uk/clientfiles/File/Summer%202010.pdf) |
| RK5 | Sherwood Forest Hospitals NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.sfh-tr.nhs.uk/staff-zone/keep-in-touch-with-teamsfh/), [2](https://sfh-tr.nhs.uk/staff-zone/new-starters/) |
| R1D | Shropshire Community Health NHS Trust | No MX returned for the domain checked | [1](https://www.shropscommunityhealth.nhs.uk/breastfeeding-service) |
| RTR | South Tees Hospitals NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.southtees.nhs.uk/wp-content/uploads/2021/10/Talking-Point-January-2017.pdf) |
| R0B | South Tyneside and Sunderland NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.stsft.nhs.uk/get-involved/share-your-feedback) |
| RTP | Surrey and Sussex Healthcare NHS Trust | NHSmail found on checked pages | [1](https://www.surreyandsussex.nhs.uk/find-contact-us/contact-us) |
| RDR | Sussex Community NHS Foundation Trust | No qualifying address confirmed. Direct site retrieval failed. | — |
| RX2 | Sussex Partnership NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.sussexpartnership.nhs.uk/our-services/using-our-services/your-experience-patient/feedback-advice-and-complaints), [2](https://www.sussexpartnership.nhs.uk/about-us/news-events) |
| RX3 | Tees, Esk and Wear Valleys NHS Foundation Trust | No qualifying address confirmed | [1](https://www.tewv.nhs.uk/wp-content/uploads/2021/09/L803E-v3-NG-TW-Section-48-LD-easyread.pdf#page=9) |
| RBV | The Christie NHS Foundation Trust | MX pointed to a reserved `.invalid` hostname | [1](https://www.christie.nhs.uk/your-treatment-and-care/living-with-and-beyond-cancer/patient-support-services/spiritual-care-and-chaplaincy) |
| REN | The Clatterbridge Cancer Centre NHS Foundation Trust | No qualifying address confirmed | [1](https://www.clatterbridgecc.nhs.uk/about-us/news/eye-proton-service) |
| RNA | The Dudley Group NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.dgft.nhs.uk/about-our-trust/privacy-notice/accessing-your-health-records/), [2](https://www.dgft.nhs.uk/contact-us/) |
| RAS | The Hillingdon Hospitals NHS Foundation Trust | NHSmail found on checked pages | [1](https://thh.nhs.uk/contact-us) |
| RQW | The Princess Alexandra Hospital NHS Trust | Only an older policy PDF supports the address with MX. | [1](https://www.pah.nhs.uk/contact/), [2](https://www.pah.nhs.uk/wp-content/uploads/2025/06/Local-Anti-fraud-Policy-SIGN-2_0.pdf) |
| RL1 | The Robert Jones and Agnes Hunt Orthopaedic Hospital NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.rjah.nhs.uk/contact-us/social-media/) |
| RFR | The Rotherham NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.therotherhamft.nhs.uk/patients-and-visitors/bedside-information/feedback), [2](https://www.therotherhamft.nhs.uk/home/privacy-notice) |
| RRJ | The Royal Orthopaedic Hospital NHS Foundation Trust | NHSmail found on checked pages | [1](https://roh.nhs.uk/patient-experience/pals-patient-advice-and-liaison-service), [2](https://roh.nhs.uk/doc-men-hidden/corporate-information/annual-reporting2/complaints-annual-report/65-annual-complaints-and-patient-experience-report-2021-2022-1/file) |
| RL4 | The Royal Wolverhampton NHS Trust | No MX returned for the domain checked | [1](https://royalwolverhampton.nhs.uk/contact-us/), [2](https://www.royalwolverhampton.nhs.uk/wp-content/uploads/2026/09/Group-Trust-Board-in-Public-Meeting-Pack-19-May-2026_.pdf) |
| RXW | The Shrewsbury and Telford Hospital NHS Trust | No MX returned for the domain checked | [1](https://www.jobs.sath.nhs.uk/foi), [2](https://www.sath.nhs.uk/uncategorized/nhs-mail/) |
| RET | The Walton Centre NHS Foundation Trust | The current contact page gives a replacement NHSmail address. | [1](https://www.thewaltoncentre.nhs.uk/patient-and-family-experience/), [2](https://www.thewaltoncentre.nhs.uk/Downloads/Your-treatment-and-care/Day-cases/Patient%20and%20Visitor%20info%20guide.pdf) |
| RA9 | Torbay and South Devon NHS Foundation Trust | No MX returned for the domain checked | [1](https://www.torbayandsouthdevon.nhs.uk/services/patient-advice-and-liaison-service/) |
| RWD | United Lincolnshire Teaching Hospitals NHS Trust | The live e-learning page now gives NHSmail for both support contacts. | [1](https://website.ulh.nhs.uk/ictelearning/) |
| RRV | University College London Hospitals NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.uclh.nhs.uk/our-services/find-service/mycare-uclh/get-help-mycare-uclh), [2](https://www.uclh.nhs.uk/contact/work-us) |
| RTG | University Hospitals of Derby and Burton NHS Foundation Trust | NHSmail found on checked pages | [1](https://www.uhdb.nhs.uk/patient-advice-and-liaison-service-pals/), [2](https://www.uhdb.nhs.uk/freedom-of-information-foi) |
| RWE | University Hospitals of Leicester NHS Trust | Trust explicitly retired the published domain | [1](https://www.uhleicester.nhs.uk/news/important-changes-to-uhl-email-addresses/) |
| RK9 | University Hospitals Plymouth NHS Trust | NHSmail found on checked pages | [1](https://www.plymouthhospitals.nhs.uk/contact-us/) |
| RYR | University Hospitals Sussex NHS Foundation Trust | No MX returned for the domain checked | [1](https://pathology.uhsussex.nhs.uk/pug/general-information/news-updates?catid=2&id=54%3Anews-latest-updates-2017&view=article) |
| RWG | West Hertfordshire Teaching Hospitals NHS Trust | The older leaflet redirects and the contact page gives NHSmail. | [1](https://www.westhertshospitals.nhs.uk/contact-us), [2](https://www.westhertshospitals.nhs.uk/patientinformation/documents/Gynaecology/28-1181_V4_The%20Gynaecology_MDT.pdf) |
| RKE | Whittington Health NHS Trust | Legacy service pages give old contact details. Current material gives NHSmail. | [1](https://www.whittington.nhs.uk/default.asp?c=5536), [2](https://www.whittington.nhs.uk/default.asp?c=4770) |
| RY7 | Wirral Community Health and Care NHS Foundation Trust | No qualifying address confirmed | [1](https://www.wchc.nhs.uk/help/accessibility/) |
| RBL | Wirral University Teaching Hospital NHS Foundation Trust | NHSmail found on checked pages | [1](https://wuth.nhs.uk/contact-us/), [2](https://www.wuth.nhs.uk/contact-us/feedback-compliments-concerns-and-complaints/) |
| RWP | Worcestershire Acute Hospitals NHS Trust | No MX returned for the domain checked | [1](https://www.worcsacute.nhs.uk/documents/news/faqspcip-cqcreport/?layout=file) |
| RX8 | Yorkshire Ambulance Service NHS Trust | Historical domain returned no MX after NHSmail migration | [1](https://www.yas.nhs.uk/contact-us/contact-us/) |

[data]: ../data/organisations/nhs-trusts.json
[issue]: https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/34
[pr38]: https://github.com/ctsquire/uk-post-quantum-readiness-tracker/pull/38
[pr47]: https://github.com/ctsquire/uk-post-quantum-readiness-tracker/pull/47
[pr50]: https://github.com/ctsquire/uk-post-quantum-readiness-tracker/pull/50
[eec]: https://eastofenglandcommunityhealthandcare.nhs.uk/working-with-us/armed-forces-and-defence-community/
[rename]: https://www.england.nhs.uk/publication/east-of-england-community-health-and-care-nhs-trust/
[ghc]: https://foi.ghc.nhs.uk/responses/adoption-of-ihra-definition-and-contact-details/
