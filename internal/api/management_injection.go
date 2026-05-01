package api

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// serveManagementHTMLWithInjection injects a script into the SPA HTML that
// enhances the existing OAuth dialog with auto-open browser support.
//
// When the SPA's "开始授权" button is clicked and an OAuth authorization URL
// appears in the dialog, the script automatically opens it in a new browser
// window/tab via window.open, matching the one-click UX of cockpit-tools'
// native desktop OAuth flow.
func (s *Server) serveManagementHTMLWithInjection(c *gin.Context, htmlFile string) {
	data, err := os.ReadFile(htmlFile)
	if err != nil {
		c.File(htmlFile)
		return
	}

	const injection = `<script>
(function(){
var authUrlObserver=null;

// Watch DOM for OAuth authorization URLs appearing in the dialog
function watchOAuthUrl(){
  var check=function(){
    // Look for the auth URL text element in the OAuth dialog
    var els=document.querySelectorAll('[class*="url"],p,div');
    for(var i=0;i<els.length;i++){
      var t=els[i].textContent||"";
      if(t.indexOf("oauth/authorize")>=0||t.indexOf("oauth2/v2/auth")>=0||
         t.indexOf("iflow.cn/oauth")>=0||t.indexOf("googleapis.com")>=0){
        // Found an OAuth URL — auto-open it
        var url=t.trim();
        var w=window.open(url,"_blank");
        if(!w||w.closed){
          navigator.clipboard.writeText(url).catch(function(){});
        }
        return true;
      }
    }
    return false;
  };
  // Poll for OAuth URL appearance (SPA updates DOM asynchronously)
  if(authUrlObserver)clearInterval(authUrlObserver);
  var attempts=0;
  authUrlObserver=setInterval(function(){
    if(check()||++attempts>30)clearInterval(authUrlObserver);
  },500);
}

// Add floating button
var b=document.createElement("button");
b.innerHTML="⚡ 一键授权";
Object.assign(b.style,{
  position:"fixed",bottom:"16px",right:"16px",zIndex:"9999",
  padding:"10px 18px",background:"#2563eb",color:"#fff",
  border:"none",borderRadius:"10px",fontSize:"13px",
  fontWeight:"600",cursor:"pointer",
  boxShadow:"0 4px 12px rgba(37,99,235,.4)",display:"none"
});
b.onclick=function(){
  // Trigger the existing "增加 OAuth 登录" button in the SPA
  document.querySelectorAll("button").forEach(function(el){
    if(el.textContent.indexOf("增加 OAuth")>=0)el.click();
  });
  // Start watching for OAuth URL
  watchOAuthUrl();
};

// Show button only on relevant pages
function check(){
  var p=window.location.pathname;
  b.style.display=(p.indexOf("/auth-files")>=0)?"block":"none";
}
check();
window.addEventListener("popstate",check);
document.body.appendChild(b);

// Also intercept the SPA's own "开始授权" button clicks
document.addEventListener("click",function(e){
  var btn=e.target.closest("button");
  if(!btn)return;
  if(btn.textContent.indexOf("开始授权")>=0){
    // Watch for OAuth URL appearing after a short delay
    setTimeout(watchOAuthUrl,1000);
  }
},true);
})();
</script>
</body>`

	w := c.Writer
	htmlStr := string(data)
	modified := strings.Replace(htmlStr, "</body>", injection, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(modified)))
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(modified))
}
