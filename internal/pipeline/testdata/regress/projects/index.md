---
layout: default
title: Projects
---
<ul class="posts">
{% for post in paginator.posts %}
<li><a href="{{ post.url }}">{{ post.title }}</a></li>
{% endfor %}
</ul>
{% if paginator.previous_page %}<p><a href="{{ paginator.previous_page_path }}">prev</a></p>{% endif %}
{% if paginator.next_page %}<p><a href="{{ paginator.next_page_path }}">next</a></p>{% else %}<p class="end">No more results.</p>{% endif %}
