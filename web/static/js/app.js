// URL Shortener 2026 - Dashboard Javascript Controller

document.addEventListener('DOMContentLoaded', () => {
    // DOM Elements - Shortener
    const shortenForm = document.getElementById('shorten-form');
    const longUrlInput = document.getElementById('long-url');
    const customAliasInput = document.getElementById('custom-alias');
    const expiresInSelect = document.getElementById('expires-in');
    const btnShorten = document.getElementById('btn-shorten');
    const btnText = document.getElementById('btn-text');
    const btnLoader = document.getElementById('btn-loader');
    const resultBox = document.getElementById('result-box');
    const shortenedUrlInput = document.getElementById('shortened-url');
    const btnCopy = document.getElementById('btn-copy');
    const expiryNotice = document.getElementById('expiry-notice');
    const errorBox = document.getElementById('error-box');
    const errorMessage = document.getElementById('error-message');

    // DOM Elements - Analytics
    const analyticsCodeInput = document.getElementById('analytics-code');
    const btnTrack = document.getElementById('btn-track');
    const statsDashboard = document.getElementById('stats-dashboard');
    const statsEmptyState = document.getElementById('stats-empty-state');
    
    // DOM Elements - Stats Panels
    const statTotalClicks = document.getElementById('stat-total-clicks');
    const listReferrers = document.getElementById('list-referrers');
    const listBrowsers = document.getElementById('list-browsers');
    const chartBars = document.getElementById('chart-bars');
    const logsTbody = document.getElementById('logs-tbody');

    // Handle Copy to Clipboard
    btnCopy.addEventListener('click', () => {
        shortenedUrlInput.select();
        shortenedUrlInput.setSelectionRange(0, 99999); // For mobile devices
        
        navigator.clipboard.writeText(shortenedUrlInput.value)
            .then(() => {
                btnCopy.textContent = 'Copied!';
                btnCopy.style.background = '#10b981';
                setTimeout(() => {
                    btnCopy.textContent = 'Copy';
                    btnCopy.style.background = 'rgba(255, 255, 255, 0.08)';
                }, 2000);
            })
            .catch(err => {
                console.error('Failed to copy text: ', err);
            });
    });

    // Handle Form Submit for URL Shortening
    shortenForm.addEventListener('submit', async (e) => {
        e.preventDefault();
        
        // Hide previous alerts
        resultBox.classList.add('hidden');
        errorBox.classList.add('hidden');
        
        // Set loading state
        btnText.textContent = 'Creating link...';
        btnLoader.classList.remove('hidden');
        btnShorten.disabled = true;

        const payload = {
            long_url: longUrlInput.value.trim(),
            custom_alias: customAliasInput.value.trim(),
            expires_in_minutes: parseInt(expiresInSelect.value)
        };

        try {
            const response = await fetch('/api/v1/shorten', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json'
                },
                body: JSON.stringify(payload)
            });

            const data = await response.json();

            if (!response.ok) {
                throw new Error(data.error || 'Server error occurred during shortening');
            }

            // Display success
            shortenedUrlInput.value = data.short_url;
            
            if (data.expires_at) {
                const date = new Date(data.expires_at);
                expiryNotice.textContent = `Link expires on: ${date.toLocaleString()}`;
            } else {
                expiryNotice.textContent = 'Link is permanent and will not expire.';
            }

            resultBox.classList.remove('hidden');
            
            // Auto populate the tracking input for easy usage
            analyticsCodeInput.value = data.short_code;
            
        } catch (err) {
            errorMessage.textContent = err.message;
            errorBox.classList.remove('hidden');
        } finally {
            // Restore button
            btnText.textContent = 'Generate Short Link';
            btnLoader.classList.add('hidden');
            btnShorten.disabled = false;
        }
    });

    // Handle Analytics Lookup
    btnTrack.addEventListener('click', () => {
        const code = analyticsCodeInput.value.trim();
        if (code === '') {
            alert('Please enter a short code first.');
            return;
        }
        loadAnalytics(code);
    });

    // Allow Enter key to trigger tracking
    analyticsCodeInput.addEventListener('keypress', (e) => {
        if (e.key === 'Enter') {
            btnTrack.click();
        }
    });

    // Main fetch & render function for statistics
    async function loadAnalytics(code) {
        try {
            const response = await fetch(`/api/v1/analytics/${code}`);
            
            if (!response.ok) {
                const data = await response.json();
                throw new Error(data.error || 'Analytics not found for this code.');
            }

            const data = await response.json();
            renderDashboard(data);
            
            // Switch view
            statsEmptyState.classList.add('hidden');
            statsDashboard.classList.remove('hidden');
            
        } catch (err) {
            alert(err.message);
            statsDashboard.classList.add('hidden');
            statsEmptyState.classList.remove('hidden');
        }
    }

    // Render Stats to DOM
    function renderDashboard(data) {
        // 1. Total click counts
        statTotalClicks.textContent = data.total_clicks.toLocaleString();

        // 2. Render Referrer Progress bars
        listReferrers.innerHTML = '';
        if (data.top_referrers && data.top_referrers.length > 0) {
            data.top_referrers.forEach(ref => {
                const percentage = data.total_clicks > 0 ? (ref.count / data.total_clicks) * 100 : 0;
                listReferrers.appendChild(createProgressBarItem(ref.name, ref.count, percentage));
            });
        } else {
            listReferrers.innerHTML = '<li class="text-muted">No referrer data recorded yet.</li>';
        }

        // 3. Render Browser Progress bars
        listBrowsers.innerHTML = '';
        if (data.top_browsers && data.top_browsers.length > 0) {
            data.top_browsers.forEach(br => {
                const percentage = data.total_clicks > 0 ? (br.count / data.total_clicks) * 100 : 0;
                listBrowsers.appendChild(createProgressBarItem(br.name, br.count, percentage));
            });
        } else {
            listBrowsers.innerHTML = '<li class="text-muted">No client browser data recorded yet.</li>';
        }

        // 4. Render timeline chart (Last 7 days click logs)
        chartBars.innerHTML = '';
        if (data.clicks_over_time && data.clicks_over_time.length > 0) {
            // Find max click count to normalize heights
            const maxVal = Math.max(...data.clicks_over_time.map(pt => pt.value));
            
            data.clicks_over_time.forEach(pt => {
                // Height percentage normalized to max value (cap at 100%, min 5% for visibility)
                const heightPercent = maxVal > 0 ? Math.max((pt.value / maxVal) * 100, 5) : 5;
                
                const barWrapper = document.createElement('div');
                barWrapper.className = 'chart-bar-wrapper';
                
                barWrapper.innerHTML = `
                    <span class="chart-bar-value">${pt.value}</span>
                    <div class="chart-bar" style="height: ${heightPercent}%"></div>
                    <span class="chart-bar-label">${formatDateLabel(pt.label)}</span>
                `;
                chartBars.appendChild(barWrapper);
            });
        } else {
            // Placeholder empty bars for illustration if no clicks
            chartBars.innerHTML = '<div style="color: var(--text-muted); font-size: 0.9rem; margin-top: 3rem;">No timeline activity recorded in the past 7 days.</div>';
        }

        // 5. Render recent traffic log rows
        logsTbody.innerHTML = '';
        if (data.recent_clicks && data.recent_clicks.length > 0) {
            data.recent_clicks.forEach(click => {
                const tr = document.createElement('tr');
                const time = new Date(click.clicked_at).toLocaleString();
                const referrer = click.referrer || 'Direct';
                const simplifiedUA = simplifyUserAgent(click.user_agent);

                tr.innerHTML = `
                    <td>${time}</td>
                    <td><code>${maskIP(click.ip_address)}</code></td>
                    <td>${simplifiedUA}</td>
                    <td><span class="referrer-link">${referrer}</span></td>
                `;
                logsTbody.appendChild(tr);
            });
        } else {
            logsTbody.innerHTML = '<tr><td colspan="4" style="text-align: center; color: var(--text-muted);">No redirection logs yet.</td></tr>';
        }
    }

    // Progress Bar DOM Builder
    function createProgressBarItem(name, count, percentage) {
        const li = document.createElement('li');
        li.innerHTML = `
            <div class="list-item-meta">
                <span class="item-name">${name}</span>
                <span class="item-count">${count.toLocaleString()} clicks (${percentage.toFixed(1)}%)</span>
            </div>
            <div class="progress-bar-bg">
                <div class="progress-bar-fill" style="width: ${percentage}%"></div>
            </div>
        `;
        return li;
    }

    // Helper functions

    // Parse date labels from "YYYY-MM-DD" to "MMM DD" (e.g. "Jun 04")
    function formatDateLabel(dateStr) {
        try {
            const date = new Date(dateStr + 'T00:00:00');
            return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
        } catch {
            return dateStr;
        }
    }

    // Parse user agent into a simplified display
    function simplifyUserAgent(ua) {
        if (!ua) return 'Unknown Client';
        if (ua.includes('Firefox')) return 'Mozilla Firefox';
        if (ua.includes('Edg/')) return 'Microsoft Edge';
        if (ua.includes('Chrome') && !ua.includes('Chromium')) return 'Google Chrome';
        if (ua.includes('Safari') && !ua.includes('Chrome')) return 'Apple Safari';
        if (ua.includes('PostmanRuntime')) return 'Postman App';
        
        // Return a truncated version of the user agent
        return ua.length > 25 ? ua.substring(0, 22) + '...' : ua;
    }

    // Mask client IP address for basic privacy
    function maskIP(ip) {
        if (!ip) return '0.0.0.0';
        
        // Remove port number if present (IPv4/IPv6 compatibility)
        let cleanIP = ip.split(',')[0].trim();
        if (cleanIP.includes(':') && !cleanIP.includes('.')) {
            // IPv6
            const sections = cleanIP.split(':');
            if (sections.length > 2) {
                return `${sections[0]}:${sections[1]}:xxxx:xxxx::`;
            }
            return cleanIP;
        } else {
            // IPv4
            if (cleanIP.includes(':')) {
                cleanIP = cleanIP.split(':')[0];
            }
            const octets = cleanIP.split('.');
            if (octets.length === 4) {
                return `${octets[0]}.${octets[1]}.x.x`;
            }
            return cleanIP;
        }
    }
});
