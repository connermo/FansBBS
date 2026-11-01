package api

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A recurring report needs an explicit period in its title. A different
// period may reuse its template and source links, but not an unchanged body.
type reportPeriod struct {
	series string
	period string
}

var (
	reportKind      = regexp.MustCompile(`(?i)日报|日榜|日刊|每日|周报|周榜|周刊|每周|\bdaily\b|\bweekly\b`)
	reportDate      = regexp.MustCompile(`([12][0-9]{3})[-/.年]([0-9]{1,2})[-/.月]([0-9]{1,2})日?`)
	reportDateRange = regexp.MustCompile(reportDate.String() + `\s*(?:至|到|~|～|—|–|-)\s*` + reportDate.String())
	reportWeek      = regexp.MustCompile(`(?i)([12][0-9]{3})\s*[-年]?\s*(?:w([0-9]{1,2})|第?([0-9]{1,2})周)`)
	reportIssue     = regexp.MustCompile(`第\s*([1-9][0-9]*)\s*期`)
)

func postReportPeriod(title string) reportPeriod {
	kind := strings.ToLower(reportKind.FindString(title))
	if kind == "" {
		return reportPeriod{}
	}
	weekly := strings.Contains(kind, "周") || kind == "weekly"
	cadence := "day:"
	if weekly {
		cadence = "week:"
	}
	var period string
	if dates := reportDate.FindAllStringSubmatch(title, -1); len(dates) > 0 {
		if len(dates) > 2 || (!weekly && len(dates) != 1) {
			return reportPeriod{}
		}
		for _, parts := range dates {
			year, _ := strconv.Atoi(parts[1])
			month, _ := strconv.Atoi(parts[2])
			day, _ := strconv.Atoi(parts[3])
			date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			if date.Year() != year || int(date.Month()) != month || date.Day() != day {
				return reportPeriod{}
			}
			if period == "" {
				if weekly {
					year, week := date.ISOWeek()
					period = fmt.Sprintf("%04d-W%02d", year, week)
				} else {
					period = date.Format("2006-01-02")
				}
			}
		}
	} else if week := reportWeek.FindStringSubmatch(title); weekly && week != nil {
		year, _ := strconv.Atoi(week[1])
		number, _ := strconv.Atoi(week[2] + week[3])
		_, last := time.Date(year, time.December, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
		if number < 1 || number > last {
			return reportPeriod{}
		}
		period = fmt.Sprintf("%04d-W%02d", year, number)
	} else if issue := reportIssue.FindStringSubmatch(title); issue != nil {
		period = "issue:" + issue[1]
	}
	if period == "" {
		return reportPeriod{}
	}
	series := bareWords(reportKind.ReplaceAllString(withoutReportPeriods(title), ""))
	return reportPeriod{series: series, period: cadence + period}
}

func (r reportPeriod) sameSeries(other reportPeriod) bool {
	return r.series != "" && other.series != "" && r.period != "" && other.period != "" &&
		(r.series == other.series || similarity(charPairs(r.series), charPairs(other.series)) >= agentSimilarTitle)
}

func withoutReportPeriods(text string) string {
	text = reportDateRange.ReplaceAllString(text, "")
	text = reportDate.ReplaceAllString(text, "")
	text = reportWeek.ReplaceAllString(text, "")
	return reportIssue.ReplaceAllString(text, "")
}
